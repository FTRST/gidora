package automation

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
)

// fields lists what an action can set: fields on the edit form of a type of the
// project. The other lists of fields are only for server administrators.
func (s *Service) fields(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	// The summary is on every form without being named.
	out := []api.AutomationField{{Id: "summary", Kind: "summary"}}
	err := s.administer(r, u, false, func(tx pgx.Tx, project int64, _ access.Grants) error {
		types, err := metadata.ProjectTypes(ctx, tx, u.AccountID, project)
		if err != nil {
			return err
		}
		var custom []fields.Field
		for _, kind := range types[project] {
			form, err := fields.Screen(ctx, tx, u.AccountID, project, kind.ID)
			if err != nil {
				return err
			}
			for _, f := range form {
				if !f.Edit || slices.ContainsFunc(out, func(o api.AutomationField) bool { return o.Id == f.Key }) {
					continue
				}
				if number, ok := strings.CutPrefix(f.Key, "customfield_"); ok {
					id, err := strconv.ParseInt(number, 10, 64)
					if err != nil {
						return err
					}
					custom = append(custom, fields.Field{ID: id, Name: f.Name, Kind: f.Kind})
					out = append(out, api.AutomationField{Id: f.Key, Name: &f.Name, Kind: f.Kind})
				} else if issues.CanSet(f.Key) {
					out = append(out, api.AutomationField{Id: f.Key, Kind: f.Key})
				}
			}
		}
		custom, options, err := offered(ctx, tx, u, project, custom)
		if err != nil {
			return err
		}
		for _, f := range custom {
			if f.Choices() {
				n := slices.IndexFunc(out, func(o api.AutomationField) bool { return o.Id == f.Key() })
				choices := append([]api.CustomFieldContextOption{}, options[f.ID]...)
				out[n].Options = &choices
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
