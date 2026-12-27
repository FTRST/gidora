package jira

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/versions"
)

type pageIssue struct {
	Issue
	number   int
	local    int64
	comments []Comment
	worklogs []Worklog
	history  []History
}

func (p *importProject) readPages(ctx context.Context, c *Client, out io.Writer) error {
	previous := 0
	return c.Issues(ctx, p.project.Key, func(batch []Issue) error {
		ids := make([]string, len(batch))
		for n, i := range batch {
			ids[n] = i.ID
		}
		var saved []string
		err := p.db.QueryRow(ctx, `SELECT ARRAY(SELECT jira_id FROM jira_ids WHERE site=$1 AND kind='issue'
 AND jira_id=ANY($2) AND project_id IN (SELECT visible_projects($3)))`, p.site, ids, p.admin).Scan(&saved)
		if err != nil {
			return writeError(ctx, err)
		}
		var fresh []Issue
		page := map[string]*pageIssue{}
		all := p.people
		p.people = people{}
		for _, i := range batch {
			suffix, ok := strings.CutPrefix(i.Key, p.project.Key+"-")
			n, err := strconv.Atoi(suffix)
			if !ok || err != nil || n <= previous || n > 2147483647 || strconv.Itoa(n) != suffix {
				return invalid
			}
			p.add(changes, "Missing issue numbers left unused", n-previous-1, "")
			previous = n
			if slices.Contains(saved, i.ID) {
				continue
			}
			row := &pageIssue{Issue: i, number: n}
			page[i.Key] = row
			if err := c.Comments(ctx, i, func(comment Comment) {
				if p.leaves(comment) {
					p.add(behind, "Restricted comments", 1, i.Key)
					return
				}
				row.comments = append(row.comments, comment)
			}); err != nil {
				if errors.Is(err, missing) {
					p.add(behind, "Issues no longer available", 1, i.Key)
					continue
				}
				return err
			}
			if err := p.issue(&row.Issue); err != nil {
				return err
			}
			if err := p.report.worklogs(ctx, c, i, func(w Worklog) { row.worklogs = append(row.worklogs, w) }); err != nil {
				return err
			}
			for _, comment := range row.comments {
				p.comment(i.Key, comment)
			}
			fresh = append(fresh, i)
		}
		if len(fresh) > 0 {
			err := c.Histories(ctx, fresh, func(key string, h History) {
				p.history(key, h)
				page[key].history = append(page[key].history, h)
			})
			if err != nil {
				return err
			}
			rows := make([]*pageIssue, len(fresh))
			for n, i := range fresh {
				rows[n] = page[i.Key]
			}
			if err := p.write(ctx, func(ctx context.Context, tx pgx.Tx) error { return p.savePage(ctx, tx, rows) }); err != nil {
				return err
			}
		}
		for _, person := range p.people {
			all.add(person)
		}
		p.people = all
		_, err = fmt.Fprintf(out, "%s through %s: %d imported, %d already saved.\n", p.project.Key, batch[len(batch)-1].Key, len(fresh), len(saved))
		return err
	})
}

func (p *importProject) readTypes(ctx context.Context, db metadata.Querier) error {
	all, err := metadata.ProjectTypes(ctx, db, p.admin, p.id)
	if err != nil {
		return err
	}
	p.types = all[p.id]
	priorities, err := metadata.ProjectPriorities(ctx, db, p.admin, p.id)
	p.priorities = priorities[p.id]
	return err
}

func (p *importProject) savePage(ctx context.Context, tx pgx.Tx, rows []*pageIssue) error {
	if err := p.match(ctx, tx, p.people); err != nil {
		return err
	}
	var extra []Status
	for _, i := range rows {
		if i.Fields.Security != nil {
			if err := p.secure(ctx, tx); err != nil {
				return err
			}
		}
		if st, ok := p.mapped[i.Fields.Status.ID]; !ok || st.Category != category(i.Fields.Status) {
			extra = append(extra, i.Fields.Status)
		}
	}
	if len(extra) > 0 {
		if err := p.workflow(ctx, tx, extra); err != nil {
			return err
		}
	}
	// saveFields needs the screens, whose lock comes before that of the types.
	if _, err := tx.Exec(ctx, "SELECT version FROM screen_revision FOR UPDATE"); err != nil {
		return err
	}
	if err := metadata.LockTypes(ctx, tx, false); err != nil {
		return err
	}
	if err := metadata.LockPriorities(ctx, tx, false); err != nil {
		return err
	}
	if err := p.readTypes(ctx, tx); err != nil {
		return err
	}
	var batch pgx.Batch
	for _, i := range rows {
		if err := p.insertIssue(&batch, i); err != nil {
			return err
		}
	}
	if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
		return err
	}
	var content pgx.Batch
	if err := p.saveFields(ctx, tx, rows, &content); err != nil {
		return err
	}
	if err := p.saveResolutions(ctx, tx, rows); err != nil {
		return err
	}
	if err := p.saveComponents(ctx, tx, rows); err != nil {
		return err
	}
	if err := p.saveVersions(ctx, tx, rows); err != nil {
		return err
	}
	for _, i := range rows {
		if err := p.comments(&content, i); err != nil {
			return err
		}
		if err := p.saveWorklogs(&content, i); err != nil {
			return err
		}
		if err := p.changes(&content, i); err != nil {
			return err
		}
	}
	last := rows[len(rows)-1].number
	content.Queue(`WITH advanced AS (UPDATE projects SET last_issue_number=greatest(last_issue_number,$1)
 WHERE id=$2 AND id IN (SELECT visible_projects($3)) RETURNING id)
 UPDATE jira_imports SET last_number=greatest(last_number,$1) WHERE project_id IN (SELECT id FROM advanced)`, last, p.id, p.admin)
	return tx.SendBatch(ctx, &content).Close()
}

// oneLine returns a name that Gidora takes, or nothing.
func oneLine(name string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name)
	return strings.TrimSpace(shorten(strings.TrimSpace(clean), 255))
}

// saveComponents gives issues their components by name, and adds those that the
// project doesn't have yet. Names that differ only in case are one here. Issues don't
// tell who leads a component. p.write has locked the project.
func (p *importProject) saveComponents(ctx context.Context, tx pgx.Tx, rows []*pageIssue) error {
	var names, descriptions []string // in step, like the next two
	var on []int64
	var chosen []string
	for _, i := range rows {
		for _, c := range i.Fields.Components {
			clean := oneLine(c.Name)
			if clean != c.Name {
				p.add(changes, "Component names adjusted", 1, i.Key)
			}
			if clean == "" {
				continue
			}
			names, descriptions = append(names, clean), append(descriptions, shorten(strings.ReplaceAll(c.Description, "\x00", ""), 32767))
			on, chosen = append(on, i.local), append(chosen, clean)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO components (project_id, name, description)
 SELECT $1, name, description FROM unnest($2::text[], $3::text[]) AS c(name, description) ON CONFLICT DO NOTHING`, p.id, names, descriptions); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO issue_components (issue_id, component_id)
 SELECT x.issue, c.id FROM unnest($2::bigint[], $3::text[]) AS x(issue, name)
 JOIN components c ON c.project_id = $1 AND lower(c.name) = lower(x.name) ON CONFLICT DO NOTHING`, p.id, on, chosen)
	return err
}

// saveVersions does the same with the versions that affect or fix issues. They are in
// the order of their release dates, because issues don't tell the project's own order.
func (p *importProject) saveVersions(ctx context.Context, tx pgx.Tx, rows []*pageIssue) error {
	var names, descriptions, dates, chosen []string // the first three in step with the next two
	var released, archived, fixes []bool
	var on []int64
	for _, i := range rows {
		for n, v := range slices.Concat(i.Fields.Versions, i.Fields.FixVersions) {
			clean := oneLine(v.Name)
			if clean != v.Name {
				p.add(changes, "Version names adjusted", 1, i.Key)
			}
			if clean == "" {
				continue
			}
			description := strings.ReplaceAll(v.Description, "\x00", "")
			if len(description) > versions.MaxDescription {
				description = strings.ToValidUTF8(description[:versions.MaxDescription], "")
			}
			if day, err := time.Parse(time.DateOnly, v.ReleaseDate); err != nil || day.Year() == 0 {
				v.ReleaseDate = ""
			}
			names, descriptions, dates = append(names, clean), append(descriptions, description), append(dates, v.ReleaseDate)
			released, archived = append(released, v.Released), append(archived, v.Archived)
			on, chosen, fixes = append(on, i.local), append(chosen, clean), append(fixes, n >= len(i.Fields.Versions))
		}
	}
	if len(names) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO versions (project_id, name, description, release_date, released, archived, position)
 SELECT $1, name, description, nullif(day, '')::date, released, archived, 0
 FROM unnest($2::text[], $3::text[], $4::text[], $5::boolean[], $6::boolean[]) AS v(name, description, day, released, archived) ON CONFLICT DO NOTHING`,
		p.id, names, descriptions, dates, released, archived); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE versions v SET position = o.place
 FROM (SELECT id, row_number() OVER (ORDER BY release_date NULLS LAST, id) AS place FROM versions WHERE project_id = $1) o WHERE v.id = o.id`, p.id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO issue_versions (issue_id, version_id, fixes)
 SELECT x.issue, v.id, x.fixes FROM unnest($2::bigint[], $3::text[], $4::boolean[]) AS x(issue, name, fixes)
 JOIN versions v ON v.project_id = $1 AND lower(v.name) = lower(x.name) ON CONFLICT DO NOTHING`, p.id, on, chosen, fixes)
	return err
}

// saveResolutions gives finished issues their resolution by name, and adds the
// names that Gidora doesn't have yet.
func (p *importProject) saveResolutions(ctx context.Context, tx pgx.Tx, rows []*pageIssue) (err error) {
	if p.resolutions, err = metadata.LockResolutions(ctx, tx, true); err != nil {
		return err
	}
	var on []int64
	var chosen []int
	for _, i := range rows {
		if category(i.Fields.Status) != metadata.Finished {
			continue
		}
		r := metadata.DefaultResolution(p.resolutions)
		if name := shorten(strings.TrimSpace(i.Fields.Resolution.Name), 60); name != "" {
			var known bool
			if r, known = metadata.FindResolution(p.resolutions, "", name); !known {
				// The database can find names the same that Go tells apart.
				r = metadata.Resolution{Entry: metadata.Entry{Name: name}}
				if err := tx.QueryRow(ctx, `INSERT INTO resolutions (name, position) SELECT $1, max(position) + 1 FROM resolutions
 ON CONFLICT (lower(name)) DO UPDATE SET name = resolutions.name RETURNING id`, name).Scan(&r.ID); err != nil {
					return err
				}
				p.resolutions = append(p.resolutions, r)
			}
		}
		on, chosen = append(on, i.local), append(chosen, r.ID)
	}
	_, err = tx.Exec(ctx, "INSERT INTO issue_resolutions (issue_id, resolution_id) SELECT * FROM unnest($1::bigint[], $2::integer[])", on, chosen)
	return err
}

func (p *importProject) author(key, kind, id string) string {
	if account := p.accounts[id]; account != "" {
		return account
	}
	p.add(changes, "Importing administrator used for missing "+kind, 1, key)
	return p.admin
}

func (p *importProject) insertIssue(b *pgx.Batch, i *pageIssue) error {
	f := i.Fields
	created, err := timestamp(f.Created)
	if err != nil {
		return err
	}
	updated, err := timestamp(f.Updated)
	if err != nil {
		return err
	}
	var due *time.Time
	if f.DueDate != "" {
		day, err := time.Parse(time.DateOnly, f.DueDate)
		if err != nil {
			return invalid
		}
		due = &day
	}
	summary := shorten(strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(f.Summary)), 255)
	if summary == "" {
		summary = i.Key
	}
	if summary != f.Summary {
		p.add(changes, "Summaries adjusted", 1, i.Key)
	}
	labels := []string{}
	for _, label := range f.Labels {
		clean := shorten(strings.Join(strings.Fields(label), "-"), 255)
		if clean != label || clean == "" || slices.Contains(labels, clean) {
			p.add(changes, "Labels adjusted or omitted", 1, i.Key)
		}
		if clean != "" && !slices.Contains(labels, clean) {
			labels = append(labels, clean)
		}
	}
	kind, same, _ := p.place(&i.Issue)
	if !same {
		label := typeLabel(f.IssueType.Name)
		if !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
	}
	priority, _ := p.priority(f.Priority.Name)
	var level *int64
	if f.Security != nil {
		level = &p.level
	}
	var description []byte
	if f.Description != nil && string(f.Description) != "null" {
		description = p.documentText(f.Description, false)
	}
	raw, err := original(i.Raw)
	if err != nil {
		return err
	}
	b.Queue(`WITH saved AS (
 INSERT INTO issues (project_id,number,type_id,status_id,priority_id,summary,description,
 assignee_account_id,reporter_account_id,labels,due_date,created_at,updated_at,rank,level_id,original_estimate,remaining_estimate)
 SELECT $1,$2,$3,$4,$5,$6,$7,nullif($8::text,''),$9,$10,$11,$12,$13,$14,$15,$20,$21
 WHERE $1 IN (SELECT visible_projects($16)) RETURNING id),
 mapped AS (INSERT INTO jira_ids(site,kind,jira_id,local_id,project_id) SELECT $17,'issue',$18,id::text,$1 FROM saved)
 INSERT INTO jira_originals(issue_id,data) SELECT id,$19 FROM saved RETURNING issue_id`,
		p.id, i.number, kind.ID, p.mapped[f.Status.ID].ID, priority.ID, summary, description, p.accounts[f.Assignee.AccountID],
		p.author(i.Key, "reporter", f.Reporter.AccountID), labels, due, created, updated, issues.InitialRank(i.number), level, p.admin, p.site, i.ID, raw,
		seconds(f.TimeTracking.OriginalEstimateSeconds), seconds(f.TimeTracking.RemainingEstimateSeconds)).QueryRow(func(row pgx.Row) error { return row.Scan(&i.local) })
	return nil
}
