package jira

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/metadata"
)

func category(s Status) metadata.Category {
	if s.StatusCategory.Key == "undefined" {
		return metadata.ToDo
	}
	return s.StatusCategory.Key
}

func (p *importProject) workflow(ctx context.Context, tx pgx.Tx, in []Status) error {
	var flow string
	var version int64
	err := tx.QueryRow(ctx, `SELECT w.id::text,j.workflow_version FROM jira_imports j
 JOIN workflows w ON w.id=j.workflow_id JOIN projects p ON p.id=j.project_id AND p.workflow_id=w.id AND NOT EXISTS (SELECT FROM workflow_overrides WHERE scheme_id=p.workflow_scheme_id)
 WHERE j.project_id=$1 AND j.project_id IN (SELECT visible_projects($2))
 AND (j.workflow_version=0 OR w.version=j.workflow_version) FOR UPDATE OF w`, p.id, p.admin).Scan(&flow, &version)
	if err != nil {
		return changed
	}
	current, err := metadata.ProjectStatuses(ctx, tx, p.admin, p.id)
	if err != nil {
		return err
	}
	all, err := metadata.ReadStatuses(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, "SELECT jira_id,local_id FROM jira_ids WHERE site=$1 AND kind='status'", p.site)
	if err != nil {
		return err
	}
	saved := map[string]string{}
	var remote, local string
	_, err = pgx.ForEachRow(rows, []any{&remote, &local}, func() error { saved[remote] = local; return nil })
	if err != nil {
		return err
	}
	// Include issue-only statuses saved on earlier pages before a restart.
	for id, local := range saved {
		if st, ok := metadata.FindStatus(current, local); ok {
			p.mapped[id] = st
		}
	}
	before := len(current)
	var b pgx.Batch
	for _, s := range in {
		cat := category(s)
		if s.ID == "" || !slices.Contains(metadata.Categories, cat) {
			return invalid
		}
		name := strings.TrimSpace(s.Name)
		if name == "" {
			return invalid
		}
		st, ok := metadata.FindStatus(all, saved[s.ID])
		if !ok || st.Category != cat {
			st, err = p.findStatus(ctx, tx, all, name, cat)
			if err != nil {
				return err
			}
			if !slices.Contains(all, st) {
				all = append(all, st)
			}
			saved[s.ID] = strconv.Itoa(st.ID)
			b.Queue(`INSERT INTO jira_ids(site,kind,jira_id,local_id) VALUES ($1,'status',$2,$3)
 ON CONFLICT(site,kind,jira_id) DO UPDATE SET local_id=excluded.local_id`, p.site, s.ID, saved[s.ID])
		}
		if _, seen := p.mapped[s.ID]; !seen && !strings.EqualFold(st.Name, s.Name) {
			p.notes = append(p.notes, note{"renamed", []string{s.Name, st.Name}})
		}
		p.mapped[s.ID] = st
		if !slices.Contains(current, st) {
			current = append(current, st)
		}
	}
	todo := func(s metadata.Status) bool { return s.Category == metadata.ToDo }
	if !slices.ContainsFunc(current, todo) {
		idx := slices.IndexFunc(all, todo)
		if idx < 0 {
			st, err := p.findStatus(ctx, tx, all, "To Do", metadata.ToDo)
			if err != nil {
				return err
			}
			current = append(current, st)
		} else {
			current = append(current, all[idx])
		}
	}
	if len(current) != before {
		initial := current[slices.IndexFunc(current, todo)]
		moves := []map[string]string{{"id": "0", "name": "Create", "type": "INITIAL", "toStatusReference": strconv.Itoa(initial.ID)}}
		for pos, st := range current {
			id := strconv.Itoa(st.ID)
			moves = append(moves, map[string]string{"id": id, "name": st.Name, "type": "GLOBAL", "toStatusReference": id})
			if pos >= before {
				b.Queue("INSERT INTO workflow_statuses(workflow_id,status_id,position) VALUES ($1::text::uuid,$2,$3)", flow, st.ID, pos+1)
			}
		}
		b.Queue("UPDATE workflows SET transitions=$1,version=$2 WHERE id=$3::text::uuid", moves, version+1, flow)
		b.Queue("SELECT snapshot_workflow($1::text::uuid)", flow)
		b.Queue("UPDATE jira_imports SET workflow_version=$1 WHERE project_id=$2 AND project_id IN (SELECT visible_projects($3))", version+1, p.id, p.admin)
	}
	if b.Len() == 0 {
		return nil
	}
	return tx.SendBatch(ctx, &b).Close()
}

func (p *importProject) findStatus(ctx context.Context, tx pgx.Tx, all []metadata.Status, name string, cat metadata.Category) (metadata.Status, error) {
	base := shorten(name, 60)
	for _, st := range all {
		if strings.EqualFold(st.Name, base) && st.Category == cat {
			return st, nil
		}
	}
	for n := 1; ; n++ {
		_, used := metadata.FindStatus(all, base)
		if !used && strings.TrimFunc(base, unicode.IsDigit) != "" {
			break
		}
		suffix := " (" + p.project.Key + ")"
		if n > 1 {
			suffix += " " + strconv.Itoa(n)
		}
		base = shorten(name, 60-utf8.RuneCountInString(suffix)) + suffix
	}
	st := metadata.Status{Entry: metadata.Entry{Name: base}, Category: cat}
	err := tx.QueryRow(ctx, `INSERT INTO statuses(name,category,position)
 SELECT $1,$2,coalesce(max(position),0)+1 FROM statuses RETURNING id`, base, string(cat)).Scan(&st.ID)
	return st, err
}
