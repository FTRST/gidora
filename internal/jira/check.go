package jira

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/projects"
)

// Check reports each project and updates the optional people CSV after all
// projects succeed. A nil database skips comparisons with Gidora.
func (c *Client) Check(ctx context.Context, keys []string, path string, db *pgxpool.Pool, out io.Writer) error {
	if err := validateKeys(keys); err != nil {
		return err
	}
	all, original, err := readPeople(path)
	if err != nil {
		return err
	}
	d, err := compare(ctx, db)
	if err != nil {
		return err
	}
	if c.FileLimit == 0 {
		if _, err := fmt.Fprintln(out, "Files are turned off (GIDORA_ATTACHMENT_MB=0)."); err != nil {
			return err
		}
	}
	me, err := c.identity(ctx)
	if err != nil {
		return err
	}
	visible := map[string]bool{}
	for batch := range slices.Chunk(keys, 50) {
		err = values(ctx, c, platform+"project/search", url.Values{"keys": batch}, func(p Project) error {
			if slices.Contains(batch, p.Key) {
				visible[p.Key] = true
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	var definitions []struct {
		ID     string
		Schema struct{ Custom string }
	}
	if err = c.read(ctx, platform+"field", nil, nil, &definitions); err != nil {
		return err
	}
	kinds := map[string]string{}
	for _, f := range definitions {
		kinds[f.ID] = fields.Kind(f.Schema.Custom)
	}
	for _, key := range keys {
		if !visible[key] {
			return fmt.Errorf("project %s: %w", key, missing)
		}
		r := &report{fileLimit: c.FileLimit, people: people{}, kinds: kinds, statuses: map[string]Status{}, findings: map[string]*finding{}}
		if err = c.project(ctx, key, r); err != nil {
			return fmt.Errorf("check project %s: %w", key, err)
		}
		for id, p := range r.people {
			if id == me.AccountID {
				all.add(me)
			}
			all.add(p)
			r.people[id] = all[id]
		}
		if err = r.print(ctx, key, d, out); err != nil {
			return err
		}
		if c.reported != nil {
			c.reported(r)
		}
	}
	if c.reported != nil {
		c.checked = all
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if path != "" {
		return all.save(path, original)
	}
	return nil
}

func validateKeys(keys []string) error {
	if len(keys) == 0 {
		return errors.New("choose at least one project with -project")
	}
	for _, key := range keys {
		if !projects.ValidKey(key) {
			return errors.New("Gidora project keys must have 2 to 10 capital letters or digits, starting with a letter (no underscores)")
		}
	}
	return nil
}

func (c *Client) identity(ctx context.Context) (Person, error) {
	var server struct{ DeploymentType string }
	if err := c.read(ctx, platform+"serverInfo", nil, nil, &server); err != nil {
		return Person{}, err
	}
	if server.DeploymentType != "Cloud" {
		return Person{}, errors.New("use a Jira Cloud site")
	}
	var me Person
	if err := c.read(ctx, platform+"myself", nil, nil, &me); err != nil {
		return Person{}, err
	}
	if me.AccountID == "" {
		return Person{}, invalid
	}

	return me, nil
}

func (c *Client) details(ctx context.Context, key string, r *report) error {
	path := platform + "project/" + key
	var p Project
	if err := c.read(ctx, path, nil, nil, &p); err != nil {
		return err
	}
	if p.ID == "" || p.Key != key {
		return invalid
	}
	r.project = p
	r.people.add(p.Lead)
	var types []struct{ Statuses []Status }
	if err := c.read(ctx, path+"/statuses", nil, nil, &types); err != nil {
		return err
	}
	for _, t := range types {
		for _, s := range t.Statuses {
			if _, seen := r.statuses[s.ID]; !seen {
				r.order = append(r.order, s)
			}
			r.statuses[s.ID] = s
		}
	}
	if err := c.roles(ctx, path, r); err != nil {
		if !errors.Is(err, denied) && !errors.Is(err, missing) {
			return err
		}
		r.notes = append(r.notes, "Jira did not show all project roles. Membership is incomplete.")
	}
	return nil
}

func (c *Client) project(ctx context.Context, key string, r *report) error {
	if err := c.details(ctx, key, r); err != nil {
		return err
	}
	if err := c.boards(ctx, key, r); err != nil {
		if !errors.Is(err, denied) && !errors.Is(err, missing) {
			return err
		}
		r.notes = append(r.notes, "Jira did not show all boards or sprints. Counts may be incomplete.")
	}
	var estimate struct{ Count *int }
	if err := c.read(ctx, platform+"search/approximate-count", nil, map[string]string{"jql": `project = "` + key + `"`}, &estimate); err != nil {
		return err
	}
	if estimate.Count == nil {
		return invalid
	}
	r.estimate = *estimate.Count
	previous, count := 0, 0
	return c.Issues(ctx, key, func(batch []Issue) error {
		for _, i := range batch {
			suffix, ok := strings.CutPrefix(i.Key, key+"-")
			n, err := strconv.Atoi(suffix)
			if !ok || err != nil || n <= previous || strconv.Itoa(n) != suffix {
				return invalid
			}
			r.add(changes, "Missing issue numbers left unused", n-previous-1, "")
			previous = n
			if err := r.issue(i); err != nil {
				return err
			}
			if err := c.Comments(ctx, i, func(comment Comment) { r.comment(i.Key, comment) }); err != nil {
				return err
			}
		}
		if err := c.Histories(ctx, batch, r.history); err != nil {
			return err
		}
		count += len(batch)
		if c.progress != nil {
			return c.progress(key, count, r.estimate)
		}
		return nil
	})
}

func (c *Client) roles(ctx context.Context, path string, r *report) error {
	var roles []struct{ ID int64 }
	if err := c.read(ctx, path+"/roledetails", nil, nil, &roles); err != nil {
		return err
	}
	r.members = map[string]bool{}
	for _, role := range roles {
		var details struct {
			Actors []struct {
				DisplayName string
				ActorUser   Person
				ActorGroup  *struct{}
			}
		}
		if err := c.read(ctx, path+"/role/"+strconv.FormatInt(role.ID, 10), nil, nil, &details); err != nil {
			return err
		}
		for _, a := range details.Actors {
			if a.ActorGroup != nil {
				r.add(behind, "Group memberships not expanded", 1, "")
				continue
			}
			if a.ActorUser.AccountID != "" {
				a.ActorUser.DisplayName = a.DisplayName
				r.people.add(a.ActorUser)
				r.members[a.ActorUser.AccountID] = true
			}
		}
	}
	r.add(changes, "Direct role members subject to account matching", len(r.members), "")
	return nil
}

func (c *Client) boards(ctx context.Context, key string, r *report) error {
	type board struct {
		ID   int64
		Type string
	}
	return values(ctx, c, boards, url.Values{"projectKeyOrId": {key}}, func(b board) error {
		r.add(changes, "Boards counted only", 1, "")
		if b.Type != "scrum" {
			return nil
		}
		return values(ctx, c, boards+"/"+strconv.FormatInt(b.ID, 10)+"/sprint", url.Values{}, func(_ struct{}) error {
			r.add(comes, "Sprints on Scrum boards (J3)", 1, "")
			return nil
		})
	})
}
