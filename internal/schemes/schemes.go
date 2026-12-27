// Package schemes manages permission schemes: who has which permission in the
// projects that use one.
package schemes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/projects"
)

const path = "/rest/api/3/permissionscheme"

type service struct {
	auth     *auth.Service
	projects *projects.Service
}

// Routes adds the operations for permission schemes.
func Routes(mux *http.ServeMux, a *auth.Service, p *projects.Service) {
	s := service{a, p}
	const one, project = path + "/{schemeId}", "/rest/api/3/project/{projectIdOrKey}/permissionscheme"
	const grants, grant = one + "/permission", one + "/permission/{permissionId}"
	for pattern, handler := range map[string]func(http.ResponseWriter, *http.Request, auth.User) error{
		"GET " + path: s.list, "POST " + path: s.create,
		"GET " + one: s.get, "PUT " + one: s.update, "DELETE " + one: s.remove,
		"GET " + grants: s.grants, "POST " + grants: s.addGrant,
		"GET " + grant: s.grant, "DELETE " + grant: s.removeGrant,
		"GET " + project: s.assigned, "PUT " + project: s.assign,
		"PUT /rest/gidora/1/permissionscheme/{schemeId}/default": s.setDefault,
		"GET /rest/gidora/1/project/{projectIdOrKey}/access":     s.access,
	} {
		mux.HandleFunc(pattern, a.Require(handler))
	}
}

var (
	missing       = httpapi.Fail(http.StatusNotFound, "The permission scheme was not found.")
	missingGrant  = httpapi.Fail(http.StatusNotFound, "The permission grant was not found.")
	adminsOnly    = httpapi.Fail(http.StatusForbidden, "Only server administrators can manage permission schemes.")
	missingPerson = httpapi.Fail(http.StatusNotFound, "The person was not found.")
)

// pathID reads an ID from the address. No row has the ID 0.
func pathID(r *http.Request, name string) int64 {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// expanded says whether the answer has the grants. Any value of expand asks for them.
func expanded(q url.Values) bool { return q.Get("expand") != "" }

// read returns the schemes that u may see, all or the one with this ID: server
// administrators see every scheme, and others the schemes of the projects that
// they administer.
func (s service) read(ctx context.Context, db metadata.Querier, r *http.Request, u auth.User, id int64, grants bool) ([]api.PermissionScheme, error) {
	rows, err := db.Query(ctx, `SELECT s.id, s.name, s.description, s.version, s.id = default_permission_scheme() AS chosen,
			(SELECT count(*) FROM projects p WHERE p.permission_scheme_id = s.id AND p.id IN (SELECT visible_projects($1)))
		FROM permission_schemes s
		WHERE ($2::bigint = 0 OR s.id = $2) AND (
			EXISTS (SELECT 1 FROM users WHERE account_id = $1 AND active AND administrator)
			OR s.id IN (SELECT p.permission_scheme_id FROM projects p
				JOIN project_permissions g ON g.project_id = p.id
				WHERE g.account_id = $1 AND g.permission = $3 AND p.id IN (SELECT visible_projects($1))))
		ORDER BY chosen DESC, lower(s.name)`, u.AccountID, id, access.AdministerProjects)
	if err != nil {
		return nil, err
	}
	base := s.auth.Origin(r) + path
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v api.PermissionScheme, err error) {
		var id, version, used int64
		var description string
		var chosen bool
		err = row.Scan(&id, &v.Name, &description, &version, &chosen, &used)
		v.Id, v.Description, v.Self = &id, &description, new(fmt.Sprintf("%s/%d", base, id))
		v.AdditionalProperties = map[string]any{"version": version, "projects": used, "default": chosen}
		return v, err
	})
	if err != nil || !grants {
		return out, err
	}
	ids := make([]int64, len(out))
	for i, v := range out {
		ids[i] = *v.Id
	}
	byScheme, err := s.readGrants(ctx, db, r, ids)
	for i, v := range out {
		list := append([]api.PermissionGrant{}, byScheme[*v.Id]...)
		out[i].Permissions = &list
	}
	return out, err
}

// readGrants returns the grants of schemes that the viewer may see.
func (s service) readGrants(ctx context.Context, db metadata.Querier, r *http.Request, ids []int64) (map[int64][]api.PermissionGrant, error) {
	rows, err := db.Query(ctx, `SELECT g.scheme_id, g.id, g.permission, g.holder,
			coalesce(n.name, g.role_id::text, g.account_id, 'customfield_' || g.field_id), coalesce(g.group_id::text, g.role_id::text, g.account_id, 'customfield_' || g.field_id)
		FROM permission_grants g LEFT JOIN groups n ON n.id = g.group_id
		WHERE g.scheme_id = ANY($1) ORDER BY g.id`, ids)
	if err != nil {
		return nil, err
	}
	base := s.auth.Origin(r) + path
	out := map[int64][]api.PermissionGrant{}
	var scheme, id int64
	var permission, kind string
	var parameter, value *string
	_, err = pgx.ForEachRow(rows, []any{&scheme, &id, &permission, &kind, &parameter, &value}, func() error {
		out[scheme] = append(out[scheme], api.PermissionGrant{
			Id: new(id), Permission: new(permission), Self: new(fmt.Sprintf("%s/%d/permission/%d", base, scheme, id)),
			Holder: &api.PermissionHolder{Type: kind, Parameter: parameter, Value: value},
		})
		parameter, value = nil, nil
		return nil
	})
	return out, err
}

// one reads a single scheme.
func (s service) one(ctx context.Context, db metadata.Querier, r *http.Request, u auth.User, id int64, grants bool) (api.PermissionScheme, error) {
	if id <= 0 {
		return api.PermissionScheme{}, missing
	}
	found, err := s.read(ctx, db, r, u, id, grants)
	if err == nil && len(found) == 0 {
		err = missing
	}
	if err != nil {
		return api.PermissionScheme{}, err
	}
	return found[0], nil
}

// snapshot runs do with everything it reads from one moment, so that a version
// always belongs to the grants beside it.
func (s service) snapshot(ctx context.Context, do func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.auth.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, do)
}

func (s service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var found []api.PermissionScheme
	err := s.snapshot(r.Context(), func(tx pgx.Tx) (err error) {
		found, err = s.read(r.Context(), tx, r, u, 0, expanded(r.URL.Query()))
		return err
	})
	if err != nil {
		return err
	}
	found = append([]api.PermissionScheme{}, found...)
	httpapi.JSON(w, http.StatusOK, api.PermissionSchemes{PermissionSchemes: &found})
	return nil
}

func (s service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var out api.PermissionScheme
	err := s.snapshot(r.Context(), func(tx pgx.Tx) (err error) {
		out, err = s.one(r.Context(), tx, r, u, pathID(r, "schemeId"), expanded(r.URL.Query()))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s service) schemeGrants(r *http.Request, u auth.User) (list []api.PermissionGrant, err error) {
	err = s.snapshot(r.Context(), func(tx pgx.Tx) error {
		found, err := s.one(r.Context(), tx, r, u, pathID(r, "schemeId"), true)
		if err == nil {
			list = *found.Permissions
		}
		return err
	})
	return list, err
}

func (s service) grants(w http.ResponseWriter, r *http.Request, u auth.User) error {
	list, err := s.schemeGrants(r, u)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.PermissionGrants{Permissions: &list})
	return nil
}

func (s service) grant(w http.ResponseWriter, r *http.Request, u auth.User) error {
	list, err := s.schemeGrants(r, u)
	if err != nil {
		return err
	}
	id := pathID(r, "permissionId")
	i := slices.IndexFunc(list, func(g api.PermissionGrant) bool { return *g.Id == id })
	if i < 0 {
		return missingGrant
	}
	httpapi.JSON(w, http.StatusOK, list[i])
	return nil
}

// change is the body of a request to create or update a scheme. Nil leaves
// something as it is.
type change struct {
	Name        *string                `json:"name"`
	Description *string                `json:"description"`
	Version     *int64                 `json:"version"`
	Permissions *[]api.PermissionGrant `json:"permissions"`
}

func readChange(w http.ResponseWriter, r *http.Request) (change, error) {
	in, err := httpapi.Read[change](w, r)
	if err != nil {
		return in, err
	}
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
	}
	if in.Name == nil || *in.Name == "" || utf8.RuneCountInString(*in.Name) > 80 {
		return in, httpapi.Invalid(map[string]string{"name": "Enter a name of up to 80 characters."})
	}
	return in, nil
}

// write runs do for a server administrator, who can't lose that right meanwhile.
func (s service) write(ctx context.Context, u auth.User, do func(pgx.Tx) error) error {
	if !u.Administrator {
		return adminsOnly
	}
	err := pgx.BeginFunc(ctx, s.auth.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		var admin bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
			return err
		}
		if !admin {
			return adminsOnly
		}
		return do(tx)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "permission_schemes_name" {
		return &httpapi.Error{Status: http.StatusConflict, Fields: map[string]string{"name": "Another permission scheme uses this name."}}
	}
	return err
}

// lock takes the scheme before the groups and roles in it, like access.Require,
// so it waits for every change that relies on its grants.
func lock(ctx context.Context, tx pgx.Tx, id int64) (version int64, err error) {
	err = tx.QueryRow(ctx, "SELECT version FROM permission_schemes WHERE id = $1 FOR UPDATE", id).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		err = missing
	}
	return version, err
}

func (s service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return adminsOnly
	}
	in, err := readChange(w, r)
	if err != nil {
		return err
	}
	if in.Permissions == nil {
		in.Permissions = &[]api.PermissionGrant{}
	}
	var out api.PermissionScheme
	err = s.write(r.Context(), u, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(r.Context(), `INSERT INTO permission_schemes (name, description)
			VALUES ($1, coalesce($2, '')) RETURNING id`, in.Name, in.Description).Scan(&id)
		if err != nil {
			return err
		}
		if err := replace(r.Context(), tx, id, *in.Permissions); err != nil {
			return err
		}
		out, err = s.one(r.Context(), tx, r, u, id, expanded(r.URL.Query()))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, out)
	return nil
}

func (s service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return adminsOnly
	}
	in, err := readChange(w, r)
	if err != nil {
		return err
	}
	id := pathID(r, "schemeId")
	var out api.PermissionScheme
	err = s.write(r.Context(), u, func(tx pgx.Tx) error {
		version, err := lock(r.Context(), tx, id)
		if err != nil {
			return err
		}
		if in.Version != nil && *in.Version != version {
			return httpapi.Fail(http.StatusConflict, "The permission scheme changed. Read it again.")
		}
		if in.Permissions != nil {
			if err := replace(r.Context(), tx, id, *in.Permissions); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(r.Context(), `UPDATE permission_schemes SET name = $2, description = coalesce($3, description),
			version = version + 1 WHERE id = $1`, id, in.Name, in.Description); err != nil {
			return err
		}
		out, err = s.one(r.Context(), tx, r, u, id, expanded(r.URL.Query()))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s service) setDefault(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id := pathID(r, "schemeId")
	err := s.write(r.Context(), u, func(tx pgx.Tx) error {
		if _, err := lock(r.Context(), tx, id); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), "UPDATE permission_default SET scheme_id=$1", id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id := pathID(r, "schemeId")
	err := s.write(r.Context(), u, func(tx pgx.Tx) error {
		if _, err := lock(r.Context(), tx, id); err != nil {
			return err
		}
		var chosen bool
		if err := tx.QueryRow(r.Context(), "SELECT default_permission_scheme() = $1", id).Scan(&chosen); err != nil {
			return err
		}
		if chosen {
			return httpapi.Fail(http.StatusConflict, "Keep the default permission scheme.")
		}
		// Whoever gives a project this scheme locks it first, so this sees every use.
		var used bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM projects
			WHERE permission_scheme_id = $1 AND id IN (SELECT visible_projects($2)))`, id, u.AccountID).Scan(&used); err != nil {
			return err
		}
		if used {
			return httpapi.Fail(http.StatusConflict, "First choose another permission scheme for the projects that use this one.")
		}
		if err := access.InTrash(r.Context(), tx, "p.permission_scheme_id = $1", id); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), "DELETE FROM permission_schemes WHERE id = $1", id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s service) addGrant(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return adminsOnly
	}
	in, err := httpapi.Read[api.PermissionGrant](w, r)
	if err != nil {
		return err
	}
	scheme := pathID(r, "schemeId")
	var out api.PermissionGrant
	err = s.write(r.Context(), u, func(tx pgx.Tx) error {
		if _, err := lock(r.Context(), tx, scheme); err != nil {
			return err
		}
		rows, err := resolve(r.Context(), tx, []api.PermissionGrant{in})
		if err != nil {
			return err
		}
		id, err := rows[0].insert(r.Context(), tx, scheme)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Fail(http.StatusBadRequest, "The permission scheme has this grant already.")
		}
		if err != nil {
			return err
		}
		if err := touch(r.Context(), tx, scheme); err != nil {
			return err
		}
		all, err := s.readGrants(r.Context(), tx, r, []int64{scheme})
		if err != nil {
			return err
		}
		out = all[scheme][slices.IndexFunc(all[scheme], func(g api.PermissionGrant) bool { return *g.Id == id })]
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, out)
	return nil
}

func (s service) removeGrant(w http.ResponseWriter, r *http.Request, u auth.User) error {
	scheme, id := pathID(r, "schemeId"), pathID(r, "permissionId")
	err := s.write(r.Context(), u, func(tx pgx.Tx) error {
		if _, err := lock(r.Context(), tx, scheme); err != nil {
			return err
		}
		var role *int64
		err := tx.QueryRow(r.Context(), "DELETE FROM permission_grants WHERE scheme_id = $1 AND id = $2 RETURNING role_id", scheme, id).Scan(&role)
		if errors.Is(err, pgx.ErrNoRows) {
			// Documented as 400, unlike reading one.
			return httpapi.Fail(http.StatusBadRequest, "The permission grant was not found.")
		}
		if err != nil {
			return err
		}
		if role != nil && *role == access.LeadRole {
			return httpapi.Fail(http.StatusBadRequest, "The role of the lead must keep every project permission.")
		}
		return touch(r.Context(), tx, scheme)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func touch(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, "UPDATE permission_schemes SET version = version + 1 WHERE id = $1", id)
	return err
}

// assigned returns the scheme of a project to those who administer it.
func (s service) assigned(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	var out api.PermissionScheme
	err = s.snapshot(r.Context(), func(tx pgx.Tx) error {
		id, err := administered(r.Context(), tx, u, p.ID)
		if err != nil {
			return err
		}
		out, err = s.one(r.Context(), tx, r, u, id, expanded(r.URL.Query()))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s service) find(r *http.Request, u auth.User) (projects.Project, error) {
	return s.projects.Find(r.Context(), u, strings.ToUpper(r.PathValue("projectIdOrKey")))
}

// administered returns the scheme of the project if u may administer the project.
func administered(ctx context.Context, tx pgx.Tx, u auth.User, project int64) (scheme int64, err error) {
	var may bool
	err = tx.QueryRow(ctx, `SELECT p.permission_scheme_id, u.administrator OR EXISTS (SELECT 1 FROM project_permissions g
			WHERE g.project_id = p.id AND g.account_id = u.account_id AND g.permission = $3)
		FROM projects p JOIN users u ON u.account_id = $2 AND u.active
		WHERE p.id = $1 AND p.id IN (SELECT visible_projects($2))`, project, u.AccountID, access.AdministerProjects).Scan(&scheme, &may)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, httpapi.Fail(http.StatusNotFound, "The project was not found.")
	}
	if err == nil && !may {
		err = httpapi.Fail(http.StatusForbidden, "Only people who can manage the project can see its permissions.")
	}
	return scheme, err
}

func (s service) assign(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	in, err := httpapi.Read[api.IdBean](w, r)
	if err != nil {
		return err
	}
	var out api.PermissionScheme
	err = pgx.BeginFunc(r.Context(), s.auth.DB, func(tx pgx.Tx) error {
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		if _, err := access.Require(r.Context(), tx, u.AccountID, p.ID, access.Administer); err != nil {
			return err
		}
		var id int64
		err := tx.QueryRow(r.Context(), "SELECT id FROM permission_schemes WHERE id = $1 FOR SHARE", in.Id).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return missing
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE projects SET permission_scheme_id = $2
			WHERE id = $1 AND id IN (SELECT visible_projects($3))`, p.ID, id, u.AccountID); err != nil {
			return err
		}
		out, err = s.one(r.Context(), tx, r, u, id, expanded(r.URL.Query()))
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// access says why someone has each of their permissions in a project.
func (s service) access(w http.ResponseWriter, r *http.Request, u auth.User) error {
	account := r.URL.Query().Get("accountId")
	if account == "" {
		return httpapi.Fail(http.StatusBadRequest, "accountId is missing.")
	}
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	reasons := map[access.Permission][]api.AccessReason{}
	err = s.snapshot(r.Context(), func(tx pgx.Tx) error {
		if _, err := administered(r.Context(), tx, u, p.ID); err != nil {
			return err
		}
		var admin, sees bool
		err := tx.QueryRow(r.Context(), `SELECT administrator, active AND account_id IN (SELECT project_viewers($3)) FROM users
			WHERE account_id = $1 AND account_id IN (SELECT visible_users($2))`, account, u.AccountID, p.ID).Scan(&admin, &sees)
		if errors.Is(err, pgx.ErrNoRows) {
			return missingPerson
		}
		if err != nil || !sees {
			return err // Whoever can't see the project can do nothing there.
		}
		if admin {
			for _, p := range access.All() {
				if !p.Global() && p.Allows(true, nil) {
					reasons[p] = []api.AccessReason{{Type: "administrator"}}
				}
			}
		}
		// Explain conditional grants without revealing any issue values.
		rows, err := tx.Query(r.Context(), `SELECT g.permission, g.holder, r.name, n.name, g.field
			FROM (SELECT permission, holder, role_id, group_id, NULL::text AS field FROM project_permissions
					WHERE project_id = $1 AND account_id = $2
				UNION ALL
				SELECT s.permission, s.holder, NULL, NULL, f.name FROM permission_grants s JOIN projects p ON p.permission_scheme_id = s.scheme_id
					LEFT JOIN custom_fields f ON f.id = s.field_id
					WHERE p.id = $1 AND (s.holder IN ('reporter', 'assignee') OR NOT f.trashed)) g
			LEFT JOIN roles r ON r.id = g.role_id LEFT JOIN groups n ON n.id = g.group_id
			WHERE $1 IN (SELECT visible_projects($3))
			ORDER BY array_position(ARRAY['projectRole', 'group', 'user', 'projectLead', 'reporter', 'assignee', 'userCustomField'], g.holder),
				n.name IS NOT NULL, lower(n.name), g.field`, p.ID, account, u.AccountID)
		if err != nil {
			return err
		}
		var permission access.Permission
		var kind api.AccessReasonType
		var role, group, field *string
		_, err = pgx.ForEachRow(rows, []any{&permission, &kind, &role, &group, &field}, func() error {
			reasons[permission] = append(reasons[permission], api.AccessReason{Type: kind, Role: role, Group: group, Field: field})
			role, group, field = nil, nil, nil
			return nil
		})
		return err
	})
	if err != nil {
		return err
	}
	out := api.ProjectAccess{AccountId: account}
	out.Permissions = make([]struct {
		Permission string             `json:"permission"`
		Reasons    []api.AccessReason `json:"reasons"`
	}, 0, len(reasons))
	keys := access.All()
	slices.Sort(keys)
	for _, p := range keys {
		if list := reasons[p]; list != nil {
			out.Permissions = append(out.Permissions, struct {
				Permission string             `json:"permission"`
				Reasons    []api.AccessReason `json:"reasons"`
			}{string(p), list})
		}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
