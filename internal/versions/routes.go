package versions

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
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

// Routes adds the operations, except those that also change issues.
func Routes(mux *http.ServeMux, accounts *auth.Service, list *projects.Service) {
	s := service{accounts, list}
	mux.HandleFunc("POST "+path, accounts.Require(s.create))
	mux.HandleFunc("GET "+path+"/{id}", accounts.Require(s.get))
	mux.HandleFunc("POST "+path+"/{id}/move", accounts.Require(s.move))
	mux.HandleFunc("GET "+path+"/{id}/relatedIssueCounts", accounts.Require(s.related))
	mux.HandleFunc("GET "+path+"/{id}/unresolvedIssueCount", accounts.Require(s.unresolved))
	mux.HandleFunc("GET /rest/api/3/project/{projectIdOrKey}/versions", accounts.Require(s.all))
	mux.HandleFunc("GET /rest/api/3/project/{projectIdOrKey}/version", accounts.Require(s.page))
}

// render returns all in the API's format, with the progress if r expands it.
func render(r *http.Request, db metadata.Querier, origin string, u auth.User, all []Version) ([]api.Version, error) {
	out := make([]api.Version, len(all))
	for n, v := range all {
		out[n] = v.API(origin)
	}
	if !slices.Contains(strings.Split(strings.Join(r.URL.Query()["expand"], ","), ","), "issuesstatus") {
		return out, nil
	}
	issues, err := counts(r.Context(), db, u.AccountID, true, all...)
	if err != nil {
		return nil, err
	}
	for n, v := range all {
		out[n].IssuesStatusForFixVersion = issues[v.ID].api()
	}
	return out, nil
}

func (s service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	v, err := Find(r.Context(), s.DB, u.AccountID, r.PathValue("id"))
	if err != nil {
		return err
	}
	out, err := render(r, s.DB, s.Origin(r), u, []Version{v})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out[0])
	return nil
}

func (s service) related(w http.ResponseWriter, r *http.Request, u auth.User) error {
	v, err := Find(r.Context(), s.DB, u.AccountID, r.PathValue("id"))
	if err != nil {
		return err
	}
	fixed, err := counts(r.Context(), s.DB, u.AccountID, true, v)
	if err != nil {
		return err
	}
	affected, err := counts(r.Context(), s.DB, u.AccountID, false, v)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, api.VersionIssueCounts{Self: new(Self(s.Origin(r), v.ID)), IssuesFixedCount: new(fixed[v.ID].total()), IssuesAffectedCount: new(affected[v.ID].total()),
		IssueCountWithCustomFieldsShowingVersion: new(int64), CustomFieldUsage: &[]api.VersionUsageInCustomField{}})
	return nil
}

func (s service) unresolved(w http.ResponseWriter, r *http.Request, u auth.User) error {
	v, err := Find(r.Context(), s.DB, u.AccountID, r.PathValue("id"))
	if err != nil {
		return err
	}
	issues, err := counts(r.Context(), s.DB, u.AccountID, true, v)
	if err != nil {
		return err
	}
	total := issues[v.ID].total()
	httpapi.JSON(w, http.StatusOK, api.VersionUnresolvedIssuesCount{Self: new(Self(s.Origin(r), v.ID)), IssuesCount: &total,
		IssuesUnresolvedCount: new(total - issues[v.ID][metadata.Finished])})
	return nil
}

func (s service) all(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.projects.Find(r.Context(), u, r.PathValue("projectIdOrKey"))
	if err != nil {
		return err
	}
	found, err := Read(r.Context(), s.DB, u.AccountID, "v.project_id = $2", p.ID)
	if err != nil {
		return err
	}
	out, err := render(r, s.DB, s.Origin(r), u, found)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// status is what a list can be limited to.
func (v Version) status() string {
	switch {
	case v.Archived:
		return "archived"
	case v.Released:
		return "released"
	}
	return "unreleased"
}

// sorted orders all, which is in the order of the project, as orderBy says. Versions
// without a date come last.
func sorted(all []Version, orderBy string) error {
	if orderBy == "" {
		return nil
	}
	name, down := strings.CutPrefix(orderBy, "-")
	if !down {
		// An unescaped + in an address arrives as a space.
		name = strings.TrimLeft(name, "+ ")
	}
	sign := 1
	if down {
		sign = -1
	}
	text := func(get func(Version) string) func(a, b Version) int {
		return func(a, b Version) int {
			return sign * cmp.Compare(strings.ToLower(get(a)), strings.ToLower(get(b)))
		}
	}
	date := func(get func(Version) *time.Time) func(a, b Version) int {
		return func(a, b Version) int {
			x, y := get(a), get(b)
			switch {
			case x == nil && y == nil:
				return 0
			case x == nil:
				return 1
			case y == nil:
				return -1
			}
			return sign * x.Compare(*y)
		}
	}
	var by func(a, b Version) int
	switch name {
	case "sequence":
		if down {
			slices.Reverse(all)
		}
		return nil
	case "name":
		by = text(func(v Version) string { return v.Name })
	case "description":
		by = text(func(v Version) string { return v.Description })
	case "startDate":
		by = date(func(v Version) *time.Time { return v.Start })
	case "releaseDate":
		by = date(func(v Version) *time.Time { return v.Release })
	default:
		return httpapi.Fail(http.StatusBadRequest, "orderBy can be description, name, releaseDate, sequence or startDate, also with - or + in front.")
	}
	slices.SortStableFunc(all, by)
	return nil
}

func (s service) page(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx, q := r.Context(), r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	wanted := strings.FieldsFunc(strings.Join(q["status"], ","), func(r rune) bool { return r == ',' || r == ' ' })
	for _, name := range wanted {
		if name != "released" && name != "unreleased" && name != "archived" {
			return httpapi.Fail(http.StatusBadRequest, "status can be released, unreleased and archived, with commas between them.")
		}
	}
	p, err := s.projects.Find(ctx, u, r.PathValue("projectIdOrKey"))
	if err != nil {
		return err
	}
	found, err := Read(ctx, s.DB, u.AccountID, "v.project_id = $2 AND (strpos(lower(v.name), lower($3)) > 0 OR strpos(lower(v.description), lower($3)) > 0)", p.ID, q.Get("query"))
	if err != nil {
		return err
	}
	if len(wanted) > 0 {
		found = slices.DeleteFunc(found, func(v Version) bool { return !slices.Contains(wanted, v.status()) })
	}
	if err := sorted(found, q.Get("orderBy")); err != nil {
		return err
	}
	shown := httpapi.Slice(found, startAt, maxResults)
	values, err := render(r, s.DB, s.Origin(r), u, shown)
	if err != nil {
		return err
	}
	total := int64(len(found))
	self, next, last := httpapi.PageLinks(r, s.Origin(r), startAt, maxResults, len(shown), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanVersion{Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values})
	return nil
}

// date is a day in a request: absent, removed with null or an empty text, or given.
type date struct {
	given, wrong bool
	day          *time.Time
}

func (d *date) UnmarshalJSON(raw []byte) error {
	var text *string
	d.given = true
	if json.Unmarshal(raw, &text) != nil {
		d.wrong = true
	} else if text != nil && *text != "" {
		day, err := time.Parse(time.DateOnly, *text)
		// PostgreSQL has no year 0.
		d.day, d.wrong = &day, err != nil || day.Year() == 0
	}
	return nil
}

// over returns the day after the change.
func (d date) over(before *time.Time) *time.Time {
	if d.given {
		return d.day
	}
	return before
}

// Input is the body of a create or update request.
type Input struct {
	Name                *string `json:"name"`
	Description         *string `json:"description"`
	StartDate           date    `json:"startDate"`
	ReleaseDate         date    `json:"releaseDate"`
	Released            *bool   `json:"released"`
	Archived            *bool   `json:"archived"`
	Project             *string `json:"project"`
	ProjectID           *int64  `json:"projectId"`
	MoveUnfixedIssuesTo *string `json:"moveUnfixedIssuesTo"`
	Driver              *string `json:"driver"`
	Approvers           []any   `json:"approvers"`
}

// ReadInput checks the texts of the request and removes the spaces around the name.
func ReadInput(w http.ResponseWriter, r *http.Request) (Input, error) {
	in, err := httpapi.Read[Input](w, r)
	if err != nil {
		return in, err
	}
	errs := map[string]string{}
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
		if *in.Name == "" || utf8.RuneCountInString(*in.Name) > 255 || strings.ContainsFunc(*in.Name, unicode.IsControl) {
			errs["name"] = badName
		}
	}
	if in.Description != nil && (len(*in.Description) > MaxDescription || strings.Contains(*in.Description, "\x00")) {
		errs["description"] = "Use at most 16,384 bytes."
	}
	if in.StartDate.wrong {
		errs["startDate"] = "Use a date such as 2027-01-31."
	}
	if in.ReleaseDate.wrong {
		errs["releaseDate"] = "Use a date such as 2027-01-31."
	}
	if in.Driver != nil && *in.Driver != "" {
		errs["driver"] = "Versions have no driver."
	}
	if len(in.Approvers) > 0 {
		errs["approvers"] = "Versions have no approvers."
	}
	if len(errs) > 0 {
		return in, httpapi.Invalid(errs)
	}
	return in, nil
}

// MaxDescription counts bytes, as published.
const MaxDescription = 16384

const badName = "Use 1 to 255 characters on one line."

// save stores v, which has no ID if it's new, and returns it as it is then. New ones
// are last. The caller has locked the project.
func save(ctx context.Context, tx pgx.Tx, viewer string, v Version, in Input) (Version, error) {
	if in.Name != nil {
		v.Name = *in.Name
	}
	if in.Description != nil {
		v.Description = *in.Description
	}
	if in.Released != nil {
		v.Released = *in.Released
	}
	if in.Archived != nil {
		v.Archived = *in.Archived
	}
	v.Start, v.Release = in.StartDate.over(v.Start), in.ReleaseDate.over(v.Release)
	if v.Start != nil && v.Release != nil && v.Start.After(*v.Release) {
		field := "releaseDate"
		if in.StartDate.given && !in.ReleaseDate.given {
			field = "startDate"
		}
		return v, httpapi.Invalid(map[string]string{field: "The release can't be before the start."})
	}
	var err error
	if v.ID == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO versions (project_id, name, description, start_date, release_date, released, archived, position)
			SELECT $1, $2, $3, $4, $5, $6, $7, coalesce(max(position), 0) + 1 FROM versions WHERE project_id = $1 RETURNING id`,
			v.ProjectID, v.Name, v.Description, v.Start, v.Release, v.Released, v.Archived).Scan(&v.ID)
	} else {
		_, err = tx.Exec(ctx, "UPDATE versions SET name = $2, description = $3, start_date = $4, release_date = $5, released = $6, archived = $7 WHERE id = $1",
			v.ID, v.Name, v.Description, v.Start, v.Release, v.Released, v.Archived)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "versions_name" {
		return v, httpapi.Invalid(map[string]string{"name": "Another version of the project has this name."})
	}
	if err != nil {
		return v, err
	}
	return Find(ctx, tx, viewer, strconv.FormatInt(v.ID, 10))
}

func (s service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	in, err := ReadInput(w, r)
	if err != nil {
		return err
	}
	if in.Name == nil {
		return httpapi.Invalid(map[string]string{"name": badName})
	}
	if in.MoveUnfixedIssuesTo != nil {
		return httpapi.Invalid(map[string]string{"moveUnfixedIssuesTo": "A new version has no issues."})
	}
	var name string
	switch {
	case in.ProjectID != nil:
		name = strconv.FormatInt(*in.ProjectID, 10)
	case in.Project != nil:
		name = *in.Project
	default:
		return httpapi.Invalid(map[string]string{"projectId": "Name the project."})
	}
	p, err := s.projects.Find(ctx, u, name)
	if err != nil {
		return err
	}
	var v Version
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := access.Require(ctx, tx, u.AccountID, p.ID, access.AdministerProjects); err != nil {
			return err
		}
		v, err = save(ctx, tx, u.AccountID, Version{ProjectID: p.ID}, in)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, v.API(s.Origin(r)))
	return nil
}

// Update changes before, whose project the caller has locked.
func Update(ctx context.Context, tx pgx.Tx, viewer string, before Version, in Input) (Version, error) {
	if in.Project != nil && *in.Project != before.ProjectKey || in.ProjectID != nil && *in.ProjectID != before.ProjectID {
		return before, httpapi.Invalid(map[string]string{"projectId": "A version can't change its project."})
	}
	return save(ctx, tx, viewer, before, in)
}

// Lock finds the version and locks its project, so that the version and those of
// issues stay as they are. It refuses people who don't administer the project.
func Lock(ctx context.Context, tx pgx.Tx, viewer, id string) (Version, error) {
	v, err := Find(ctx, tx, viewer, id)
	if err != nil {
		return v, err
	}
	if _, err := access.Require(ctx, tx, viewer, v.ProjectID, access.AdministerProjects); err != nil {
		return v, err
	}
	return Find(ctx, tx, viewer, id)
}

func (s service) move(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	if _, err := Find(ctx, s.DB, u.AccountID, r.PathValue("id")); err != nil {
		return err
	}
	in, err := httpapi.Read[api.VersionMoveBean](w, r)
	if err != nil {
		return err
	}
	if (in.After == nil) == (in.Position == nil) || in.Position != nil && !in.Position.Valid() {
		return httpapi.Fail(http.StatusBadRequest, "Send either after, or position with Earlier, Later, First or Last.")
	}
	var v Version
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if v, err = Lock(ctx, tx, u.AccountID, r.PathValue("id")); err != nil {
			return err
		}
		return place(ctx, tx, u.AccountID, v, in)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, v.API(s.Origin(r)))
	return nil
}
