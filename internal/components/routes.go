package components

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/projects"
)

type service struct {
	*auth.Service
	projects *projects.Service
}

// ErrMissing also answers for a component of a project that the reader can't see.
var ErrMissing = httpapi.Fail(http.StatusNotFound, "The component was not found.")

// Routes adds the operations, except deletion, which changes issues.
func Routes(mux *http.ServeMux, accounts *auth.Service, list *projects.Service) {
	s := service{accounts, list}
	const path = "/rest/api/3/component"
	mux.HandleFunc("GET "+path, accounts.Require(s.search))
	mux.HandleFunc("POST "+path, accounts.Require(s.create))
	mux.HandleFunc("GET "+path+"/{id}", accounts.Require(s.get))
	mux.HandleFunc("PUT "+path+"/{id}", accounts.Require(s.update))
	mux.HandleFunc("GET "+path+"/{id}/relatedIssueCounts", accounts.Require(s.related))
	mux.HandleFunc("GET /rest/api/3/project/{projectIdOrKey}/components", accounts.Require(s.all))
	mux.HandleFunc("GET /rest/api/3/project/{projectIdOrKey}/component", accounts.Require(s.page))
}

// Find returns the visible component with the ID in text.
func Find(ctx context.Context, db metadata.Querier, viewer, text string) (Component, error) {
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return Component{}, ErrMissing
	}
	found, err := Read(ctx, db, viewer, "c.id = $2", id)
	if err != nil {
		return Component{}, err
	}
	if len(found) == 0 {
		return Component{}, ErrMissing
	}
	return found[0], nil
}

func (s service) answer(w http.ResponseWriter, r *http.Request, u auth.User, status int, c Component) error {
	out, err := render(r.Context(), s.DB, s.Origin(r), u, []Component{c})
	if err != nil {
		return err
	}
	httpapi.JSON(w, status, out[0])
	return nil
}

func (s service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	c, err := Find(r.Context(), s.DB, u.AccountID, r.PathValue("id"))
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusOK, c)
}

func (s service) related(w http.ResponseWriter, r *http.Request, u auth.User) error {
	c, err := Find(r.Context(), s.DB, u.AccountID, r.PathValue("id"))
	if err != nil {
		return err
	}
	n, err := counts(r.Context(), s.DB, u.AccountID, []Component{c})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.ComponentIssuesCount{Self: new(Self(s.Origin(r), c.ID)), IssueCount: new(n[c.ID])})
	return nil
}

func (s service) all(w http.ResponseWriter, r *http.Request, u auth.User) error {
	source, err := fromHere(r)
	if err != nil {
		return err
	}
	p, err := s.projects.Find(r.Context(), u, r.PathValue("projectIdOrKey"))
	if err != nil {
		return err
	}
	found, err := Read(r.Context(), s.DB, u.AccountID, "c.project_id = $2 AND $3", p.ID, source)
	if err != nil {
		return err
	}
	out, err := render(r.Context(), s.DB, s.Origin(r), u, found)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// fromHere is false if r asks for components of Compass only, which Gidora doesn't have.
func fromHere(r *http.Request) (bool, error) {
	switch r.URL.Query().Get("componentSource") {
	case "", "jira", "auto":
		return true, nil
	case "compass":
		return false, nil
	}
	return false, httpapi.Fail(http.StatusBadRequest, "componentSource can be jira, compass or auto.")
}

// matching is a condition for components with the text $3 in the name or description.
const matching = "(strpos(lower(c.name), lower($3)) > 0 OR strpos(lower(c.description), lower($3)) > 0)"

// sorted orders all, which is by name, as orderBy says.
func sorted(all []Component, orderBy string, issues map[int64]int64, people map[string]auth.User, names ...string) error {
	name, down := strings.CutPrefix(orderBy, "-")
	if !down {
		// An unescaped + in an address arrives as a space.
		name = strings.TrimLeft(name, "+ ")
	}
	if name == "" && orderBy == "" {
		return nil
	}
	if !slices.Contains(names, name) {
		return httpapi.Fail(http.StatusBadRequest, "orderBy can be "+strings.Join(names, ", ")+", also with - or + in front.")
	}
	lead := func(c Component) string {
		if c.Lead == nil {
			return ""
		}
		return strings.ToLower(people[*c.Lead].DisplayName)
	}
	if name == "name" {
		if down {
			slices.Reverse(all)
		}
		return nil
	}
	slices.SortStableFunc(all, func(a, b Component) int {
		var n int
		switch name {
		case "description":
			n = cmp.Compare(strings.ToLower(a.Description), strings.ToLower(b.Description))
		case "issueCount":
			n = cmp.Compare(issues[a.ID], issues[b.ID])
		case "lead":
			n = cmp.Compare(lead(a), lead(b))
		}
		if down {
			return -n
		}
		return n
	})
	return nil
}

func (s service) page(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx, q := r.Context(), r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	source, err := fromHere(r)
	if err != nil {
		return err
	}
	p, err := s.projects.Find(ctx, u, r.PathValue("projectIdOrKey"))
	if err != nil {
		return err
	}
	found, err := Read(ctx, s.DB, u.AccountID, "c.project_id = $2 AND "+matching+" AND $4", p.ID, q.Get("query"), source)
	if err != nil {
		return err
	}
	issues, err := counts(ctx, s.DB, u.AccountID, found)
	if err != nil {
		return err
	}
	var leads []string
	for _, c := range found {
		if c.Lead != nil {
			leads = append(leads, *c.Lead)
		}
	}
	people, err := auth.ReadUsers(ctx, s.DB, leads)
	if err != nil {
		return err
	}
	if err := sorted(found, q.Get("orderBy"), issues, people, "description", "issueCount", "lead", "name"); err != nil {
		return err
	}
	shown := httpapi.Slice(found, startAt, maxResults)
	full, err := render(ctx, s.DB, s.Origin(r), u, shown)
	if err != nil {
		return err
	}
	values := make([]api.ComponentWithIssueCount, len(full))
	for n, c := range full {
		values[n] = api.ComponentWithIssueCount{
			Self: c.Self, Id: c.Id, Name: c.Name, Description: c.Description, Project: c.Project, ProjectId: c.ProjectId,
			Lead: c.Lead, Assignee: c.Assignee, RealAssignee: c.RealAssignee, IsAssigneeTypeValid: c.IsAssigneeTypeValid,
			AssigneeType:     new(api.ComponentWithIssueCountAssigneeType(*c.AssigneeType)),
			RealAssigneeType: new(api.ComponentWithIssueCountRealAssigneeType(*c.RealAssigneeType)),
			IssueCount:       new(issues[shown[n].ID]),
		}
	}
	total := int64(len(found))
	self, next, last := httpapi.PageLinks(r, s.Origin(r), startAt, maxResults, len(shown), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanComponentWithIssueCount{Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values})
	return nil
}

// search lists the components of the named projects, or of all.
func (s service) search(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx, q := r.Context(), r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	names := strings.FieldsFunc(strings.Join(q["projectIdsOrKeys"], ","), func(r rune) bool { return r == ',' })
	if len(names) > 50 {
		return httpapi.Fail(http.StatusBadRequest, "At most 50 projects are allowed.")
	}
	ids := []int64{}
	for _, name := range names {
		p, err := s.projects.Find(ctx, u, strings.TrimSpace(name))
		if err != nil {
			return err
		}
		ids = append(ids, p.ID)
	}
	found, err := Read(ctx, s.DB, u.AccountID, "(NOT $4 OR c.project_id = ANY($2)) AND "+matching, ids, q.Get("query"), len(ids) > 0)
	if err != nil {
		return err
	}
	if err := sorted(found, q.Get("orderBy"), nil, nil, "description", "name"); err != nil {
		return err
	}
	shown := httpapi.Slice(found, startAt, maxResults)
	values := make([]api.ComponentJsonBean, len(shown))
	for n, c := range shown {
		short := c.Short(s.Origin(r))
		values[n] = api.ComponentJsonBean{Self: short.Self, Id: short.Id, Name: short.Name, Description: short.Description}
	}
	total := int64(len(found))
	self, next, last := httpapi.PageLinks(r, s.Origin(r), startAt, maxResults, len(shown), total)
	httpapi.JSON(w, http.StatusOK, api.PageBean2ComponentJsonBean{Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values})
	return nil
}

// read checks the texts of the request and removes the spaces around the name.
func read(w http.ResponseWriter, r *http.Request, fresh bool) (api.ProjectComponent, error) {
	in, err := httpapi.Read[api.ProjectComponent](w, r)
	if err != nil {
		return in, err
	}
	errs := map[string]string{}
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
	}
	if fresh && in.Name == nil || in.Name != nil && (*in.Name == "" || utf8.RuneCountInString(*in.Name) > 255 || strings.ContainsFunc(*in.Name, unicode.IsControl)) {
		errs["name"] = "Use 1 to 255 characters on one line."
	}
	if in.Description != nil && (utf8.RuneCountInString(*in.Description) > 32767 || strings.Contains(*in.Description, "\x00")) {
		errs["description"] = "Use at most 32,767 characters."
	}
	if in.AssigneeType != nil && !in.AssigneeType.Valid() {
		errs["assigneeType"] = "Use PROJECT_DEFAULT, COMPONENT_LEAD, PROJECT_LEAD or UNASSIGNED."
	}
	if in.LeadUserName != nil && *in.LeadUserName != "" {
		errs["leadUserName"] = "Use leadAccountId."
	}
	if len(errs) > 0 {
		return in, httpapi.Invalid(errs)
	}
	return in, nil
}

// checkLead refuses a new lead who isn't active or can't see the project, with the same
// answer as for an unknown account.
func checkLead(ctx context.Context, tx pgx.Tx, u auth.User, project int64, lead *string) error {
	if lead == nil {
		return nil
	}
	if err := access.LockRoles(ctx, tx, u.AccountID, project, *lead); err != nil {
		return err
	}
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users u WHERE u.account_id = $1 AND u.active AND u.account_id IN (SELECT project_viewers($2)))`, *lead, project).Scan(&ok)
	if err == nil && !ok {
		err = httpapi.Invalid(map[string]string{"leadAccountId": "Choose an active person who can see the project."})
	}
	return err
}

// taken explains a name that another component has.
func taken(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "components_name" {
		return httpapi.Invalid(map[string]string{"name": "Another component of the project has this name."})
	}
	return err
}

// chosen is nil for an empty ID, which means nobody.
func chosen(id *string) *string {
	if id == nil || *id == "" {
		return nil
	}
	return id
}

func (s service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	in, err := read(w, r, true)
	if err != nil {
		return err
	}
	var name string
	switch {
	case in.Project != nil:
		name = *in.Project
	case in.ProjectId != nil:
		name = strconv.FormatInt(*in.ProjectId, 10)
	default:
		return httpapi.Invalid(map[string]string{"project": "Name the project."})
	}
	p, err := s.projects.Find(ctx, u, name)
	if err != nil {
		return err
	}
	rule, lead := projectDefault, chosen(in.LeadAccountId)
	if in.AssigneeType != nil {
		rule = string(*in.AssigneeType)
	}
	var out Component
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := access.Require(ctx, tx, u.AccountID, p.ID, access.AdministerProjects); err != nil {
			return err
		}
		if err := checkLead(ctx, tx, u, p.ID, lead); err != nil {
			return err
		}
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO components (project_id, name, description, lead_account_id, assignee_type)
			VALUES ($1, $2, coalesce($3, ''), $4, $5) RETURNING id`, p.ID, in.Name, in.Description, lead, rule).Scan(&id)
		if err != nil {
			return taken(err)
		}
		out, err = Find(ctx, tx, u.AccountID, strconv.FormatInt(id, 10))
		return err
	})
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusCreated, out)
}

func (s service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	c, err := Find(ctx, s.DB, u.AccountID, r.PathValue("id"))
	if err != nil {
		return err
	}
	in, err := read(w, r, false)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// The project first, so that nobody deletes the component in the meantime.
		if _, err := access.Require(ctx, tx, u.AccountID, c.ProjectID, access.AdministerProjects); err != nil {
			return err
		}
		before, err := Find(ctx, tx, u.AccountID, r.PathValue("id"))
		if err != nil {
			return err
		}
		if in.Project != nil && *in.Project != before.ProjectKey || in.ProjectId != nil && *in.ProjectId != before.ProjectID {
			return httpapi.Invalid(map[string]string{"project": "A component can't change its project."})
		}
		lead := before.Lead
		if in.LeadAccountId != nil && (lead == nil || *lead != *in.LeadAccountId) {
			lead = chosen(in.LeadAccountId)
			if err := checkLead(ctx, tx, u, before.ProjectID, lead); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE components SET name = coalesce($2, name), description = coalesce($3, description),
			assignee_type = coalesce($4, assignee_type), lead_account_id = $5 WHERE id = $1`,
			before.ID, in.Name, in.Description, in.AssigneeType, lead); err != nil {
			return taken(err)
		}
		c, err = Find(ctx, tx, u.AccountID, r.PathValue("id"))
		return err
	})
	if err != nil {
		return err
	}
	return s.answer(w, r, u, http.StatusOK, c)
}
