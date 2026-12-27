package issues

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/components"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// settleComponents makes the changes. The caller has locked the project, so the
// components stay until the end of the transaction.
func (i *issue) settleComponents(ctx context.Context, tx pgx.Tx, u auth.User) error {
	if !i.changesList("components") {
		return nil
	}
	offered, err := components.Read(ctx, tx, u.AccountID, "c.project_id = $2", i.projectID)
	if err != nil {
		return err
	}
	chosen, ok := settleList(i, "components", i.components, offered, func(components.Component) bool { return false })
	if !ok {
		return httpapi.Invalid(map[string]string{"components": listProblems["components"]})
	}
	i.components = chosen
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

// saveComponents stores what changed from before, and returns it for the history.
func (i issue) saveComponents(ctx context.Context, tx pgx.Tx, before []components.Component) ([]Change, error) {
	gone, fresh, changes := compareLists("components", before, i.components)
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
	rows, err := db.Query(ctx, `SELECT ic.issue_id, c.id, c.name, c.description
		FROM issue_components ic JOIN components c ON c.id = ic.component_id
		WHERE ic.issue_id = ANY($1) AND c.project_id IN (SELECT visible_projects($2))
		ORDER BY lower(c.name), c.id`, idsOf(found), viewer.AccountID)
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
		if err := access.Upkeep(ctx, tx); err != nil {
			return err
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
		return recordReplaced(ctx, tx, u, "components", had, moved, c, next)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
