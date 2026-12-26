// Package projects stores projects and who can see them.
package projects

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// Service answers the project operations.
type Service struct {
	DB   *pgxpool.Pool
	Auth *auth.Service
}

// Routes adds the project operations.
func (s *Service) Routes(mux *http.ServeMux) {
	const project, member = "/rest/api/3/project/{projectIdOrKey}", "/rest/gidora/1/project/{projectIdOrKey}/member"
	mux.HandleFunc("GET /rest/api/3/project/search", s.Auth.Require(s.search))
	mux.HandleFunc("GET /rest/api/2/project", s.Auth.Require(s.all))
	mux.HandleFunc("POST /rest/api/3/project", s.Auth.Require(s.create))
	mux.HandleFunc("GET "+project, s.Auth.Require(s.get))
	mux.HandleFunc("PUT "+project, s.Auth.Require(s.update))
	mux.HandleFunc("DELETE "+project, s.Auth.Require(s.remove))
	mux.HandleFunc("GET "+project+"/statuses", s.Auth.Require(s.statuses))
	mux.HandleFunc("GET "+member, s.Auth.Require(s.members))
	mux.HandleFunc("PUT "+member+"/{accountId}", s.Auth.Require(s.addMember))
	mux.HandleFunc("DELETE "+member+"/{accountId}", s.Auth.Require(s.removeMember))
}

// Project is a project, as stored.
type Project struct {
	ID                          int64
	Key, Name, Description, URL string
	Lead                        auth.User
}

func (p Project) api(origin string, viewer auth.User) api.Project {
	id, self := strconv.FormatInt(p.ID, 10), selfLink(origin, p.ID)
	kind, style := api.ProjectProjectTypeKeySoftware, api.ProjectStyle("classic")
	lead, no, yes := p.Lead.API(origin, viewer), false, true
	types := metadata.TypesAPI(origin)
	out := api.Project{
		Self: &self, Id: &id, Key: &p.Key, Name: &p.Name, Description: &p.Description, Lead: &lead,
		ProjectTypeKey: &kind, Style: &style, Simplified: &no, IsPrivate: &yes, IssueTypes: &types,
	}
	if p.URL != "" {
		out.Url = &p.URL
	}
	return out
}

// Link returns the short form of a project, as it appears inside an issue.
func Link(origin string, id int64, key, name string) api.Project {
	text, self, kind, no := strconv.FormatInt(id, 10), selfLink(origin, id), api.ProjectProjectTypeKeySoftware, false
	return api.Project{Self: &self, Id: &text, Key: &key, Name: &name, ProjectTypeKey: &kind, Simplified: &no}
}

func selfLink(origin string, id int64) string {
	return fmt.Sprintf("%s/rest/api/3/project/%d", origin, id)
}

// from starts every query for projects. $1 is the viewer.
const from = " FROM projects p JOIN users u ON u.account_id = p.lead_account_id WHERE p.id IN (SELECT visible_projects($1))"

func (s *Service) list(ctx context.Context, rest string, args ...any) ([]Project, error) {
	rows, err := s.DB.Query(ctx, "SELECT p.id, p.key, p.name, p.description, p.url, "+auth.Columns+from+rest, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (p Project, err error) {
		l := &p.Lead
		err = row.Scan(&p.ID, &p.Key, &p.Name, &p.Description, &p.URL, &l.AccountID, &l.Email, &l.DisplayName, &l.Administrator, &l.Active)
		return p, err
	})
}

// Find returns the project with this ID or key, also a key it had before. A
// project that u can't see is not found, so nobody learns that it exists.
func (s *Service) Find(ctx context.Context, u auth.User, idOrKey string) (Project, error) {
	id, err := strconv.ParseInt(idOrKey, 10, 64)
	if err != nil {
		id = 0 // no project has it
	}
	found, err := s.list(ctx, " AND (p.id = project_with_key($2) OR p.id = $3)", u.AccountID, idOrKey, id)
	if err != nil {
		return Project{}, err
	}
	if len(found) == 0 {
		return Project{}, httpapi.Fail(http.StatusNotFound, "The project was not found.")
	}
	return found[0], nil
}

// find is Find for the project that r names.
func (s *Service) find(r *http.Request, u auth.User) (Project, error) {
	return s.Find(r.Context(), u, r.PathValue("projectIdOrKey"))
}

// findToChange is find for something only administrators may do.
func (s *Service) findToChange(r *http.Request, u auth.User) (Project, error) {
	p, err := s.find(r, u)
	if err == nil && !u.Administrator {
		err = httpapi.Fail(http.StatusForbidden, "Only an administrator can change a project.")
	}
	return p, err
}

func (s *Service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, p.api(s.Auth.Origin(r), u))
	return nil
}

// Visible returns every project that u can see, by key. With keys, only those.
func (s *Service) Visible(ctx context.Context, u auth.User, keys []string) ([]Project, error) {
	return s.list(ctx, ` AND (cardinality($2::text[]) = 0 OR p.id IN (SELECT project_with_key(k) FROM unnest($2::text[]) k))
		ORDER BY p.key`, u.AccountID, append([]string{}, keys...))
}

// all is a version 2 operation: a list without pages, for older clients.
func (s *Service) all(w http.ResponseWriter, r *http.Request, u auth.User) error {
	found, err := s.Visible(r.Context(), u, nil)
	if err != nil {
		return err
	}
	out := make([]api.Project, len(found))
	for i, p := range found {
		out[i] = p.api(s.Auth.Origin(r), u)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// statuses lists the statuses that each issue type can have: all of them.
func (s *Service) statuses(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if _, err := s.find(r, u); err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	all := metadata.StatusesAPI(origin)
	out := make([]api.IssueTypeWithStatus, len(metadata.Types))
	for i, t := range metadata.TypesAPI(origin) {
		out[i] = api.IssueTypeWithStatus{Self: t.Self, Id: t.Id, Name: t.Name, Subtask: t.Subtask, Statuses: &all}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

var orders = map[string]string{
	"":     "p.key",
	"key":  "p.key",
	"name": "lower(p.name)",
	// Sorting by owner means by the key of the lead, which is the account ID here.
	"owner": "p.lead_account_id",
}

func (s *Service) search(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	name, direction := q.Get("orderBy"), "ASC"
	if after, ok := strings.CutPrefix(name, "-"); ok {
		name, direction = after, "DESC"
	} else {
		// An unescaped + in an address arrives as a space.
		name = strings.TrimLeft(name, "+ ")
	}
	order, ok := orders[name]
	if !ok {
		return httpapi.Fail(http.StatusBadRequest, "orderBy can be key, name or owner.")
	}
	if q.Has("propertyQuery") {
		return httpapi.Fail(http.StatusBadRequest, "propertyQuery is not supported.")
	}
	ids, keys := []int64{}, q["keys"]
	for _, text := range q["id"] {
		id, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return httpapi.Fail(http.StatusBadRequest, "id must be a whole number.")
		}
		ids = append(ids, id)
	}
	if len(ids) > 50 || len(keys) > 50 {
		return httpapi.Fail(http.StatusBadRequest, "At most 50 values are allowed for id and for keys.")
	}
	// Every project is live, of type software, and without a category.
	none := q.Has("categoryId") ||
		q.Has("status") && !slices.Contains(q["status"], "live") ||
		q.Has("typeKey") && !slices.Contains(strings.Split(q.Get("typeKey"), ","), "software")
	switch q.Get("action") {
	case "", "view", "browse":
	case "edit", "create":
		none = none || !u.Administrator
	default:
		return httpapi.Fail(http.StatusBadRequest, "action can be view, browse, edit or create.")
	}

	const where = ` AND NOT $2 AND (strpos(lower(p.key), lower($3)) > 0 OR strpos(lower(p.name), lower($3)) > 0)
		AND (NOT $4 OR p.id = ANY($5)) AND (NOT $6 OR p.key = ANY($7))`
	args := []any{u.AccountID, none, q.Get("query"), len(ids) > 0, ids, len(keys) > 0, keys}
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+from+where, args...).Scan(&total); err != nil {
		return err
	}
	found, err := s.list(r.Context(), where+" ORDER BY "+order+" "+direction+", p.id LIMIT $8 OFFSET $9", append(args, maxResults, startAt)...)
	if err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	values := make([]api.Project, len(found))
	for i, p := range found {
		values[i] = p.api(origin, u)
	}
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(values), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanProject{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values,
	})
	return nil
}

var validKey = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)

// change holds the fields that create and update share. Nil leaves one alone.
type change struct{ key, name, description, url, lead *string }

// check trims the name and returns what is wrong.
func (c *change) check() map[string]string {
	errs := map[string]string{}
	if c.key != nil && !validKey.MatchString(*c.key) {
		errs["projectKey"] = "Use 2 to 10 capital letters or digits, starting with a letter."
	}
	if c.name != nil {
		name := strings.TrimSpace(*c.name)
		c.name = &name
		if name == "" || utf8.RuneCountInString(name) > 80 {
			errs["projectName"] = "Enter a name of up to 80 characters."
		}
	}
	if c.url != nil && *c.url != "" {
		// Pages show it as a link, so it must not be able to run a script.
		if u, err := url.Parse(*c.url); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			errs["url"] = "Enter an address that starts with http:// or https://."
		}
	}
	return errs
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return httpapi.Fail(http.StatusForbidden, "Only an administrator can create a project.")
	}
	body, err := httpapi.Read[api.CreateProjectDetails](w, r)
	if err != nil {
		return err
	}
	c := change{key: &body.Key, name: &body.Name, description: body.Description, url: body.Url, lead: body.LeadAccountId}
	if c.lead == nil {
		c.lead = &u.AccountID
	}
	errs := c.check()
	if body.ProjectTypeKey != nil && *body.ProjectTypeKey != "software" {
		errs["projectTypeKey"] = "Only software projects are supported."
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	var id int64
	err = s.save(r.Context(), *c.lead, func(tx pgx.Tx) (int64, error) {
		if err := takeKey(r.Context(), tx, 0, *c.key); err != nil {
			return 0, err
		}
		err := tx.QueryRow(r.Context(), `INSERT INTO projects (key, name, description, url, lead_account_id)
			VALUES ($1, $2, coalesce($3, ''), coalesce($4, ''), $5) RETURNING id`, c.key, c.name, c.description, c.url, c.lead).Scan(&id)
		return id, err
	})
	if err != nil {
		return err
	}
	self := selfLink(s.Auth.Origin(r), id)
	httpapi.JSON(w, http.StatusCreated, api.ProjectIdentifiers{Id: &id, Key: c.key, Self: &self})
	return nil
}

func (s *Service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.findToChange(r, u)
	if err != nil {
		return err
	}
	body, err := httpapi.Read[api.UpdateProjectDetails](w, r)
	if err != nil {
		return err
	}
	c := change{key: body.Key, name: body.Name, description: body.Description, url: body.Url, lead: body.LeadAccountId}
	if errs := c.check(); len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	lead := p.Lead.AccountID
	if c.lead != nil {
		lead = *c.lead
	}
	err = s.save(r.Context(), lead, func(tx pgx.Tx) (int64, error) {
		if c.key != nil {
			if err := takeKey(r.Context(), tx, p.ID, *c.key); err != nil {
				return 0, err
			}
		}
		_, err := tx.Exec(r.Context(), `UPDATE projects SET key = coalesce($2, key), name = coalesce($3, name),
			description = coalesce($4, description), url = coalesce($5, url), lead_account_id = $6 WHERE id = $1`,
			p.ID, c.key, c.name, c.description, c.url, lead)
		return p.ID, err
	})
	if err != nil {
		return err
	}
	r.SetPathValue("projectIdOrKey", strconv.FormatInt(p.ID, 10)) // the key may have changed
	return s.get(w, r, u)
}

// takeKey makes sure that no other project had this key, and remembers the one
// that the project gives up for it. A new project has the ID 0.
func takeKey(ctx context.Context, tx pgx.Tx, projectID int64, key string) error {
	// One at a time, so a key can't be given up and taken at the same moment.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('project keys'))"); err != nil {
		return err
	}
	var taken bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM former_project_keys WHERE key = $1 AND project_id <> $2)", key, projectID).Scan(&taken)
	if err != nil {
		return err
	}
	if taken {
		return httpapi.Invalid(map[string]string{"projectKey": "Another project had this key before, and old links still use it."})
	}
	if _, err := tx.Exec(ctx, "DELETE FROM former_project_keys WHERE key = $1", key); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO former_project_keys (key, project_id) SELECT key, id FROM projects WHERE id = $1 AND key <> $2", projectID, key)
	return err
}

// save runs write, which returns the project's ID, and makes the lead a member.
func (s *Service) save(ctx context.Context, lead string, write func(pgx.Tx) (int64, error)) error {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var known bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE account_id = $1)", lead).Scan(&known); err != nil {
			return err
		}
		if !known {
			return httpapi.Invalid(map[string]string{"projectLead": "Choose a lead who has an account."})
		}
		id, err := write(tx)
		if err != nil {
			return err
		}
		return addMember(ctx, tx, id, lead)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "projects_key" {
		return httpapi.Invalid(map[string]string{"projectKey": "Another project uses this key."})
	}
	return err
}

func addMember(ctx context.Context, tx pgx.Tx, projectID int64, accountID string) error {
	_, err := tx.Exec(ctx, "INSERT INTO project_members (project_id, account_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", projectID, accountID)
	return err
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	if !u.Administrator {
		// The API documents 404 here, not 403.
		return httpapi.Fail(http.StatusNotFound, "The project was not found, or you can't delete it.")
	}
	sql := `WITH freed AS (DELETE FROM former_project_keys WHERE project_id = $1)
		UPDATE projects SET deleted_at = now() WHERE id = $1`
	switch r.URL.Query().Get("enableUndo") {
	case "", "true":
	case "false":
		sql = "DELETE FROM projects WHERE id = $1"
	default:
		return httpapi.Fail(http.StatusBadRequest, "enableUndo must be true or false.")
	}
	if _, err := s.DB.Exec(r.Context(), sql, p.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) members(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), "SELECT "+auth.Columns+` FROM users u JOIN project_members m USING (account_id)
		WHERE m.project_id = $1 ORDER BY lower(u.display_name), u.account_id`, p.ID)
	if err != nil {
		return err
	}
	users, err := pgx.CollectRows(rows, auth.ScanUser)
	if err != nil {
		return err
	}
	out := make([]api.User, len(users))
	for i, member := range users {
		out[i] = member.API(s.Auth.Origin(r), u)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) addMember(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.findToChange(r, u)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		return addMember(r.Context(), tx, p.ID, r.PathValue("accountId"))
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "project_members_account_id_fkey" {
		return httpapi.Fail(http.StatusNotFound, "The person was not found.")
	}
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) removeMember(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.findToChange(r, u)
	if err != nil {
		return err
	}
	accountID := r.PathValue("accountId")
	if accountID == p.Lead.AccountID {
		return httpapi.Fail(http.StatusBadRequest, "The project lead can't be removed. Choose another lead first.")
	}
	done, err := s.DB.Exec(r.Context(), "DELETE FROM project_members WHERE project_id = $1 AND account_id = $2", p.ID, accountID)
	if err != nil {
		return err
	}
	if done.RowsAffected() == 0 {
		return httpapi.Fail(http.StatusNotFound, "The person is not a member of this project.")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
