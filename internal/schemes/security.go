package schemes

import (
	"context"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/projects"
)

const securityPath = "/rest/api/3/issuesecurityschemes"
const levelPath = "/rest/api/3/securitylevel/"

var noSecurity = httpapi.Fail(404, "The security scheme was not found.")
var staleSecurity = httpapi.Fail(409, "Issue security changed. Reload and try again.")

func SecurityRoutes(mux *http.ServeMux, a *auth.Service, p *projects.Service) {
	s := service{a, p}
	const project = "/rest/api/3/project/{projectIdOrKey}/"
	for pattern, h := range map[string]func(http.ResponseWriter, *http.Request, auth.User) error{
		"GET " + securityPath + "/level":                                           s.securityPage,
		"GET " + securityPath + "/project":                                         s.securityPage,
		"GET " + securityPath + "/search":                                          s.securityPage,
		"GET " + securityPath + "/{issueSecuritySchemeId}/members":                 s.securityPage,
		"PUT " + securityPath + "/level/default":                                   s.securityEdit,
		"PUT " + securityPath + "/project":                                         s.securityEdit,
		"PUT " + securityPath + "/{id}":                                            s.securityEdit,
		"PUT " + securityPath + "/{schemeId}/level":                                s.securityEdit,
		"PUT " + securityPath + "/{schemeId}/level/{levelId}":                      s.securityEdit,
		"DELETE " + securityPath + "/{schemeId}/level/{levelId}":                   s.securityEdit,
		"PUT " + securityPath + "/{schemeId}/level/{levelId}/member":               s.securityEdit,
		"DELETE " + securityPath + "/{schemeId}/level/{levelId}/member/{memberId}": s.securityEdit,

		"GET " + securityPath:                         s.security,
		"GET " + securityPath + "/{id}":               s.security,
		"GET " + securityPath + "/level/member":       s.levelMembers,
		"POST " + securityPath:                        s.createSecurity,
		"DELETE " + securityPath + "/{id}":            s.deleteSecurity,
		"GET " + project + "issuesecuritylevelscheme": s.security,
		"GET " + project + "securitylevel":            s.levels,
		"GET " + levelPath + "{id}":                   s.levels,
		"PUT /rest/gidora/1/security":                 s.saveSecurity,
	} {
		mux.HandleFunc(pattern, a.Require(h))
	}
}

const readableSecurity = `(EXISTS (SELECT 1 FROM users a WHERE a.account_id=$1 AND a.active AND a.administrator)
	OR s.id IN (SELECT p.security_scheme_id FROM projects p JOIN project_permissions g ON g.project_id=p.id
	WHERE p.id IN (SELECT visible_projects($1)) AND g.account_id=$1 AND g.permission='ADMINISTER_PROJECTS'))`

func levelLink(origin string, l *api.SecurityLevel) {
	l.Self = new(origin + levelPath + *l.Id)
}

func (s service) security(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	var project int64
	if r.PathValue("projectIdOrKey") != "" {
		p, err := s.find(r, u)
		if err != nil {
			return err
		}
		project = p.ID
	}
	id := pathID(r, "id")
	if r.PathValue("id") != "" && id <= 0 {
		return noSecurity
	}
	origin := s.auth.Origin(r)
	var list []api.SecurityScheme
	err := s.snapshot(ctx, func(tx pgx.Tx) error {
		if project != 0 {
			if _, err := administered(ctx, tx, u, project); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT s.id,s.name,s.description,s.version,l.id::text,l.name,l.description,l.is_default
			FROM security_schemes s LEFT JOIN security_levels l ON l.scheme_id=s.id
			WHERE `+readableSecurity+` AND ($2::bigint=0 OR s.id=$2)
			AND ($3::bigint=0 OR s.id IN (SELECT security_scheme_id FROM projects WHERE id=$3 AND id IN (SELECT visible_projects($1))))
			ORDER BY lower(s.name),l.id`, u.AccountID, id, project)
		if err != nil {
			return err
		}
		defer rows.Close()
		list = []api.SecurityScheme{}
		for rows.Next() {
			var scheme api.SecurityScheme
			var l api.SecurityLevel
			if err := rows.Scan(&scheme.Id, &scheme.Name, &scheme.Description, &scheme.Version, &l.Id, &l.Name, &l.Description, &l.IsDefault); err != nil {
				return err
			}
			sid := strconv.FormatInt(*scheme.Id, 10)
			if len(list) == 0 || *list[len(list)-1].Id != *scheme.Id {
				scheme.Self = new(origin + securityPath + "/" + sid)
				scheme.Levels = &[]api.SecurityLevel{}
				list = append(list, scheme)
			}
			if l.Id != nil {
				levelLink(origin, &l)
				l.IssueSecuritySchemeId = &sid
				at := &list[len(list)-1]
				*at.Levels = append(*at.Levels, l)
				if *l.IsDefault {
					n, _ := strconv.ParseInt(*l.Id, 10, 64)
					at.DefaultSecurityLevelId = &n
				}
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if id != 0 || project != 0 {
			if len(list) == 0 {
				return noSecurity
			}
			all, err := members(ctx, tx, u, []string{strconv.FormatInt(*list[0].Id, 10)}, nil, nil)
			list[0].Members = &all
			return err
		}
		return err
	})
	if err != nil {
		return err
	}
	if id != 0 || project != 0 {
		httpapi.JSON(w, 200, list[0])
	} else {
		httpapi.JSON(w, 200, api.SecuritySchemes{IssueSecuritySchemes: &list})
	}
	return nil
}

func members(ctx context.Context, tx pgx.Tx, u auth.User, schemes, levels, ids []string) ([]api.SecurityLevelMember, error) {
	rows, err := tx.Query(ctx, `SELECT m.id::text,l.id::text,s.id::text,m.holder,
		coalesce(g.name,m.role_id::text,m.account_id),coalesce(m.group_id::text,m.role_id::text,m.account_id)
		FROM security_members m JOIN security_levels l ON l.id=m.level_id JOIN security_schemes s ON s.id=l.scheme_id
		LEFT JOIN groups g ON g.id=m.group_id
		WHERE `+readableSecurity+` AND ($2::text[] IS NULL OR s.id::text=ANY($2))
		AND ($3::text[] IS NULL OR l.id::text=ANY($3)) AND ($4::text[] IS NULL OR m.id::text=ANY($4)) ORDER BY m.id`, u.AccountID, schemes, levels, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (m api.SecurityLevelMember, err error) {
		m.Holder = &api.PermissionHolder{}
		err = row.Scan(&m.Id, &m.IssueSecurityLevelId, &m.IssueSecuritySchemeId, &m.Holder.Type, &m.Holder.Parameter, &m.Holder.Value)
		return m, err
	})
}

func (s service) levelMembers(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	start, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	var all []api.SecurityLevelMember
	err = s.snapshot(r.Context(), func(tx pgx.Tx) (err error) {
		all, err = members(r.Context(), tx, u, q["schemeId"], q["levelId"], q["id"])
		return err
	})
	if err != nil {
		return err
	}
	values := httpapi.Slice(all, start, size)
	total := int64(len(all))
	self, next, last := httpapi.PageLinks(r, s.auth.Origin(r), start, size, len(values), total)
	httpapi.JSON(w, 200, api.PageBeanSecurityLevelMember{Values: &values, Total: &total, StartAt: &start, MaxResults: &size, Self: self, NextPage: next, IsLast: last})
	return nil
}

func (s service) levels(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var project int64
	if r.PathValue("projectIdOrKey") != "" {
		p, err := s.find(r, u)
		if err != nil {
			return err
		}
		project = p.ID
	}
	rows, err := s.auth.DB.Query(r.Context(), `SELECT DISTINCT l.id::text,l.name,l.description,l.is_default
		FROM security_levels l LEFT JOIN projects p ON p.security_scheme_id=l.scheme_id
		WHERE (($2::bigint<>0 AND p.id=$2) OR ($2=0 AND l.id::text=$3))
		AND (`+access.VisibleLevel("$1")+` OR $2=0 AND EXISTS (SELECT 1 FROM users WHERE account_id=$1 AND active AND administrator)) ORDER BY 1`, u.AccountID, project, r.PathValue("id"))
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (l api.SecurityLevel, err error) {
		err = row.Scan(&l.Id, &l.Name, &l.Description, &l.IsDefault)
		if err == nil {
			levelLink(s.auth.Origin(r), &l)
		}
		return l, err
	})
	if err != nil {
		return err
	}
	if project != 0 {
		httpapi.JSON(w, 200, api.ProjectIssueSecurityLevels{Levels: &all})
		return nil
	}
	if len(all) == 0 {
		return httpapi.Fail(404, "The security level was not found.")
	}
	httpapi.JSON(w, 200, all[0])
	return nil
}
