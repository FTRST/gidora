package issues

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/components"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

const badComponent = "Choose components of this project."

// componentStep is a change to an issue's components that waits until the project is locked.
type componentStep struct {
	verb  string // set, add or remove
	named []reference
}

func setComponents(i *issue, value json.RawMessage) string {
	var list []json.RawMessage // null gives none
	if json.Unmarshal(value, &list) != nil {
		return badComponent
	}
	step := componentStep{verb: "set"}
	for _, raw := range list {
		ref, ok := readComponent(raw)
		if !ok {
			return badComponent
		}
		step.named = append(step.named, ref)
	}
	i.componentSteps = append(i.componentSteps, step)
	return ""
}

func readComponent(raw json.RawMessage) (reference, bool) {
	ref, ok := readReference(raw)
	return ref, ok && (ref.id != "" || ref.name != "")
}

// changeComponents is the add and remove of an update.
func (i *issue) changeComponents(verb string, value json.RawMessage) string {
	ref, ok := readComponent(value)
	if !ok {
		return badComponent
	}
	i.componentSteps = append(i.componentSteps, componentStep{verb, []reference{ref}})
	return ""
}

// settleComponents makes the changes. The caller has locked the project, so the
// components stay until the end of the transaction.
func (i *issue) settleComponents(ctx context.Context, tx pgx.Tx, u auth.User) error {
	if i.componentSteps == nil {
		return nil
	}
	offered, err := components.Read(ctx, tx, u.AccountID, "c.project_id = $2", i.projectID)
	if err != nil {
		return err
	}
	chosen := map[int64]bool{}
	for _, c := range i.components {
		chosen[c.ID] = true
	}
	for _, step := range i.componentSteps {
		if step.verb == "set" {
			clear(chosen)
		}
		for _, ref := range step.named {
			n := slices.IndexFunc(offered, func(c components.Component) bool {
				if ref.id != "" {
					return ref.id == strconv.FormatInt(c.ID, 10)
				}
				return strings.EqualFold(c.Name, strings.TrimSpace(ref.name))
			})
			if n < 0 {
				return httpapi.Invalid(map[string]string{"components": badComponent})
			}
			chosen[offered[n].ID] = step.verb != "remove"
		}
	}
	// By name, like offered.
	i.components = slices.DeleteFunc(offered, func(c components.Component) bool { return !chosen[c.ID] })
	return nil
}

// assignByComponent gives a new issue to the first person whom a component names and
// who can have it. If there is nobody, it stays without an assignee.
func (i *issue) assignByComponent(ctx context.Context, tx pgx.Tx, u auth.User) error {
	for _, c := range i.components {
		if c.Assignee == nil {
			continue
		}
		if ok, err := i.canAssign(ctx, tx, u.AccountID, *c.Assignee); err != nil {
			return err
		} else if !ok {
			continue
		}
		next := *i
		next.assignee = c.Assignee
		if ok, err := next.canSee(ctx, tx, *c.Assignee); err != nil {
			return err
		} else if ok {
			*i = next
			return nil
		}
	}
	return nil
}

func componentRemoved(c components.Component) Change {
	return Change{Field: "components", From: strconv.FormatInt(c.ID, 10), FromText: c.Name}
}

func componentAdded(c components.Component) Change {
	return Change{Field: "components", To: strconv.FormatInt(c.ID, 10), ToText: c.Name}
}

// saveComponents stores what changed from before, and returns it for the history.
func (i issue) saveComponents(ctx context.Context, tx pgx.Tx, before []components.Component) ([]Change, error) {
	has := func(list []components.Component, id int64) bool {
		return slices.ContainsFunc(list, func(c components.Component) bool { return c.ID == id })
	}
	var changes []Change
	var gone, fresh []int64
	for _, c := range before {
		if !has(i.components, c.ID) {
			gone, changes = append(gone, c.ID), append(changes, componentRemoved(c))
		}
	}
	for _, c := range i.components {
		if !has(before, c.ID) {
			fresh, changes = append(fresh, c.ID), append(changes, componentAdded(c))
		}
	}
	if len(gone) > 0 {
		if _, err := tx.Exec(ctx, "DELETE FROM issue_components WHERE issue_id = $1 AND component_id = ANY($2)", i.id, gone); err != nil {
			return nil, err
		}
	}
	if len(fresh) > 0 {
		if _, err := tx.Exec(ctx, "INSERT INTO issue_components (issue_id, component_id) SELECT $1, unnest($2::bigint[])", i.id, fresh); err != nil {
			return nil, err
		}
	}
	return changes, nil
}

// componentsOf returns the components of issues that the viewer can see, by name.
func componentsOf(ctx context.Context, db metadata.Querier, viewer auth.User, found []issue) (map[int64][]components.Component, error) {
	ids := make([]int64, len(found))
	for n, i := range found {
		ids[n] = i.id
	}
	rows, err := db.Query(ctx, `SELECT ic.issue_id, c.id, c.name, c.description
		FROM issue_components ic JOIN components c ON c.id = ic.component_id
		WHERE ic.issue_id = ANY($1) AND c.project_id IN (SELECT visible_projects($2))
		ORDER BY lower(c.name), c.id`, ids, viewer.AccountID)
	if err != nil {
		return nil, err
	}
	out := map[int64][]components.Component{}
	var id int64
	var c components.Component
	_, err = pgx.ForEachRow(rows, []any{&id, &c.ID, &c.Name, &c.Description}, func() error {
		out[id] = append(out[id], c)
		return nil
	})
	return out, err
}

func componentsAPI(list []components.Component, origin string) *[]api.ProjectComponent {
	out := make([]api.ProjectComponent, len(list))
	for n, c := range list {
		out[n] = c.Short(origin)
	}
	return &out
}

// ComponentRoutes adds the deletion of a component, which also changes issues.
func (s *Service) ComponentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("DELETE /rest/api/3/component/{id}", s.Auth.Require(s.removeComponent))
}

// removeComponent also changes the issues that the caller can't see, and says nothing
// about them.
func (s *Service) removeComponent(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx, name := r.Context(), r.PathValue("id")
	found, err := components.Find(ctx, s.DB, u.AccountID, name)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Whoever saves an issue of the project waits for this lock too.
		if _, err := access.Require(ctx, tx, u.AccountID, found.ProjectID, access.AdministerProjects); err != nil {
			return err
		}
		c, err := components.Find(ctx, tx, u.AccountID, name)
		if err != nil {
			return err
		}
		var next components.Component
		if to := r.URL.Query().Get("moveIssuesTo"); to != "" {
			next, err = components.Find(ctx, tx, u.AccountID, to)
			if err != nil {
				return err
			}
			if next.ProjectID != c.ProjectID || next.ID == c.ID {
				return components.ErrMissing
			}
		}
		had, err := issueIDs(tx.Query(ctx, "DELETE FROM issue_components WHERE component_id = $1 RETURNING issue_id", c.ID))
		if err != nil {
			return err
		}
		var moved []int64
		if next.ID != 0 {
			moved, err = issueIDs(tx.Query(ctx, `INSERT INTO issue_components (issue_id, component_id)
				SELECT unnest($1::bigint[]), $2 ON CONFLICT DO NOTHING RETURNING issue_id`, had, next.ID))
			if err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "DELETE FROM components WHERE id = $1", c.ID); err != nil {
			return err
		}
		got := make(map[int64]bool, len(moved))
		for _, id := range moved {
			got[id] = true
		}
		lost := slices.DeleteFunc(had, func(id int64) bool { return got[id] })
		if err := Touch(ctx, tx, u, lost, componentRemoved(c)); err != nil {
			return err
		}
		return Touch(ctx, tx, u, moved, componentRemoved(c), componentAdded(next))
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func issueIDs(rows pgx.Rows, err error) ([]int64, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}
