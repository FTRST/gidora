package projects

import (
	"context"
	"errors"
	"net/http"
	"net/url"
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
)

const detailsPath = "/rest/gidora/1/role/{id}"

func (s *Service) RoleAdminRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/role"
	const one = path + "/{id}"
	for _, pattern := range []string{
		"POST " + path, "GET " + one, "PUT " + one, "POST " + one, "DELETE " + one,
		"GET " + detailsPath, "PUT " + detailsPath,
	} {
		mux.HandleFunc(pattern, s.Auth.Require(s.roleAdmin))
	}
}

type roleChange struct {
	api.CreateUpdateRoleRequestBean
	Version int64 `json:"version"`
	Default *bool `json:"default"`
}

type roleDetails struct {
	api.ProjectRole
	Version int64 `json:"version"`
	Schemes int64 `json:"schemes"` // that grant the role something
	Members int64 `json:"members"`
}

func (s *Service) roleAdmin(w http.ResponseWriter, r *http.Request, u auth.User) error {
	denied := httpapi.Fail(403, "Only server administrators can manage roles.")
	if !u.Administrator {
		return denied
	}
	ctx := r.Context()
	create := r.PathValue("id") == ""
	details := strings.HasSuffix(r.Pattern, detailsPath)
	var id int64
	var err error
	if !create {
		id, err = roleID(r)
		if err != nil {
			return err
		}
	}
	var in roleChange
	if r.Method == "POST" || r.Method == "PUT" {
		if details {
			in, err = httpapi.Read[roleChange](w, r)
		} else {
			in.CreateUpdateRoleRequestBean, err = httpapi.Read[api.CreateUpdateRoleRequestBean](w, r)
		}
		if err != nil {
			return err
		}
		if in.Name != nil {
			*in.Name = strings.TrimSpace(*in.Name)
		}
		required := create || r.Method == "PUT" && !details
		if (required && in.Name == nil) || (in.Name != nil && (*in.Name == "" || utf8.RuneCountInString(*in.Name) > 80)) {
			return httpapi.Invalid(map[string]string{"name": "Enter a name of up to 80 characters."})
		}
		if !details && r.Method == "PUT" && in.Description == nil {
			in.Description = new(string)
		}
		if details && (in.Version < 1 || in.Default != nil && !*in.Default) {
			return httpapi.Fail(400, "Send the current version. To change the default, choose the new role.")
		}
	}
	var out roleDetails
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		var admin bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
			return err
		}
		if !admin {
			return denied
		}
		switch {
		case r.Method == "DELETE":
			return deleteRole(ctx, tx, u.AccountID, id, r.URL.RawQuery)
		case create:
			if err := tx.QueryRow(ctx, "INSERT INTO roles (name, description) VALUES ($1, coalesce($2, '')) RETURNING id", in.Name, in.Description).Scan(&id); err != nil {
				return err
			}
		case r.Method == "POST" || r.Method == "PUT":
			var version int64
			if err := tx.QueryRow(ctx, "SELECT version FROM roles WHERE id = $1 FOR UPDATE", id).Scan(&version); err != nil {
				return err
			}
			if details {
				if version != in.Version {
					return httpapi.Fail(409, "The role changed. Read it again.")
				}
				if in.Default != nil {
					if _, err := tx.Exec(ctx, "UPDATE role_default SET role_id = $1", id); err != nil {
						return err
					}
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE roles SET name = coalesce($2, name), description = coalesce($3, description),
				version = version + 1 WHERE id = $1`, id, in.Name, in.Description); err != nil {
				return err
			}
		}
		var v role
		err := tx.QueryRow(ctx, `SELECT `+roleColumns+`, version,
			(SELECT count(DISTINCT scheme_id) FROM permission_grants WHERE role_id = $1) + (SELECT count(DISTINCT l.scheme_id) FROM security_members m JOIN security_levels l ON l.id=m.level_id WHERE m.role_id=$1) + (SELECT count(DISTINCT scheme_id) FROM notification_lines WHERE role_id = $1),
			(SELECT count(*) FROM (SELECT project_id FROM project_members WHERE role_id = $1
				UNION ALL SELECT project_id FROM project_groups WHERE role_id = $1) used
				WHERE project_id IN (SELECT visible_projects($2)))
			FROM roles WHERE id = $1`, id, u.AccountID).Scan(&v.ID, &v.Name, &v.Description, &v.Default, &out.Version, &out.Schemes, &out.Members)
		if err != nil {
			return err
		}
		out.ProjectRole = v.info(s.Auth.Origin(r) + "/rest/api/3")
		return nil
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "roles_name" {
		return &httpapi.Error{Status: 409, Fields: map[string]string{"name": "Another role uses this name."}}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return missingRole
	}
	if err != nil {
		return err
	}
	switch {
	case r.Method == "DELETE":
		w.WriteHeader(204)
	case details:
		httpapi.JSON(w, 200, out)
	default:
		httpapi.JSON(w, 200, out.ProjectRole)
	}
	return nil
}

func deleteRole(ctx context.Context, tx pgx.Tx, viewer string, id int64, query string) error {
	q, err := url.ParseQuery(query)
	if err != nil {
		return httpapi.Fail(400, "Invalid query.")
	}
	var swap int64
	if q.Has("swap") {
		swap, err = strconv.ParseInt(q.Get("swap"), 10, 64)
		if err != nil || len(q["swap"]) != 1 || swap <= 0 || swap == id {
			return httpapi.Fail(400, "Choose a different replacement role.")
		}
	}
	// Block new memberships before finding the projects that need a swap.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('role deletion'))"); err != nil {
		return err
	}
	// Take affected projects before roles, like Require.
	if _, err := tx.Exec(ctx, `SELECT id FROM projects WHERE id IN (SELECT visible_projects($1))
		AND id IN (SELECT project_id FROM project_members WHERE role_id = $2
			UNION SELECT project_id FROM project_groups WHERE role_id = $2)
		ORDER BY id FOR UPDATE`, viewer, id); err != nil {
		return err
	}
	locked, err := tx.Exec(ctx, `SELECT id FROM roles WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`, id, swap)
	if err != nil {
		return err
	}
	if locked.RowsAffected() == 0 || swap != 0 && locked.RowsAffected() != 2 {
		return missingRole
	}
	var current, used bool
	if err := tx.QueryRow(ctx, `SELECT default_role() = $1, EXISTS(SELECT 1 FROM (
			SELECT project_id FROM project_members WHERE role_id = $1
			UNION ALL SELECT project_id FROM project_groups WHERE role_id = $1) used
		WHERE project_id IN (SELECT visible_projects($2)))`, id, viewer).Scan(&current, &used); err != nil {
		return err
	}
	if current || id == access.LeadRole {
		return httpapi.Fail(409, "Keep the lead and default roles.")
	}
	flows, err := access.WorkflowsNaming(ctx, tx, "roleIds", strconv.FormatInt(id, 10))
	if err != nil {
		return err
	}
	if len(flows) > 0 {
		return httpapi.Fail(409, "First remove the role from the moves of these workflows: "+strings.Join(flows, ", ")+".")
	}
	if swap == 0 && used {
		return httpapi.Fail(409, "Choose a replacement role.")
	}
	// The default role, which would take its place there, may allow more.
	if err := access.InTrash(ctx, tx, `EXISTS (SELECT 1 FROM project_members m WHERE m.project_id = p.id AND m.role_id = $1)
		OR EXISTS (SELECT 1 FROM project_groups g WHERE g.project_id = p.id AND g.role_id = $1)`, id); err != nil {
		return err
	}
	if swap != 0 {
		for _, table := range []string{"project_members", "project_groups"} {
			if _, err := tx.Exec(ctx, `UPDATE `+table+` SET role_id = $3 WHERE role_id = $1 AND project_id IN (SELECT visible_projects($2))`, id, viewer, swap); err != nil {
				return err
			}
		}
	}
	// What the schemes grant to the role goes with it. Comments limited to it are
	// left to their authors, also with a replacement, whose members could read more
	// than was meant for them. Nobody is told that there are any.
	_, err = tx.Exec(ctx, "DELETE FROM roles WHERE id = $1", id)
	return err
}
