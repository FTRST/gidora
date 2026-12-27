package priorities

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/projects"
)

func (s service) schemeRoutes(mux *http.ServeMux) {
	admin := func(method, path string, h func(http.ResponseWriter, *http.Request, auth.User) error) {
		mux.HandleFunc(method+" "+path, s.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if !access.Administer.Allows(u.Administrator, nil) {
				return adminsOnly
			}
			return h(w, r, u)
		}))
	}
	const all = "/rest/api/3/priorityscheme"
	const one = all + "/{schemeId}"
	admin("GET", all, s.schemes)
	admin("POST", all, s.createScheme)
	admin("GET", all+"/priorities/available", s.available)
	admin("GET", one+"/priorities", s.schemePriorities)
	admin("GET", one+"/projects", s.schemeProjects)
	admin("PUT", one, s.updateScheme)
	admin("DELETE", one, s.deleteScheme)
}

type project struct{ ID, Key, Name string }

type scheme struct {
	ID                int64
	Name, Description string
	Default           *string // the priority of new issues; nil means the first
	Priorities        []string
	Projects          []project
}

func (s scheme) id() string { return strconv.FormatInt(s.ID, 10) }

// readSchemes returns every scheme by ID, with the projects that viewer sees.
func readSchemes(ctx context.Context, db metadata.Querier, viewer string) ([]scheme, error) {
	rows, err := db.Query(ctx, `SELECT s.id, s.name, s.description, s.default_priority_id::text,
			ARRAY(SELECT i.priority_id::text FROM priority_scheme_items i JOIN priorities pr ON pr.id = i.priority_id
				WHERE i.scheme_id = s.id ORDER BY pr.position, pr.id),
			coalesce((SELECT json_agg(json_build_object('ID', p.id::text, 'Key', p.key, 'Name', p.name) ORDER BY p.key) FROM projects p
				WHERE p.priority_scheme_id = s.id AND p.id IN (SELECT visible_projects($1))), '[]')
		FROM priority_schemes s ORDER BY s.id`, viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[scheme])
}

func findScheme(ctx context.Context, tx pgx.Tx, viewer string, id int64) (scheme, error) {
	all, err := readSchemes(ctx, tx, viewer)
	if err != nil {
		return scheme{}, err
	}
	n := slices.IndexFunc(all, func(s scheme) bool { return s.ID == id })
	if n < 0 {
		return scheme{}, missingScheme
	}
	return all[n], nil
}

func schemeID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("schemeId"), 10, 64)
	if err != nil {
		return 0, httpapi.Fail(http.StatusBadRequest, "schemeId must be a whole number.")
	}
	return id, nil
}

func queryIDs(q url.Values, name string) ([]int64, error) {
	var ids []int64
	for _, text := range q[name] {
		id, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, httpapi.Fail(http.StatusBadRequest, name+" must be whole numbers.")
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func priorityWithSequence(p metadata.Priority, isDefault bool, sequence int, origin string) api.PriorityWithSequence {
	id := strconv.Itoa(p.ID)
	seq := strconv.Itoa(sequence)
	return api.PriorityWithSequence{
		Id: &id, Name: &p.Name, Description: &p.Description, StatusColor: &p.Colour, IsDefault: &isDefault,
		Sequence: &seq, Self: ptr(origin + "/rest/api/3/priority/" + id),
	}
}

func projectDetails(p project, origin string) api.ProjectDetails {
	kind, no := api.ProjectDetailsProjectTypeKeySoftware, false
	return api.ProjectDetails{Id: &p.ID, Key: &p.Key, Name: &p.Name, ProjectTypeKey: &kind, Simplified: &no,
		Self: ptr(origin + "/rest/api/3/project/" + p.ID)}
}

func nestedPriorities(priorities []api.PriorityWithSequence, self string) *api.PageBeanPriorityWithSequence {
	return &api.PageBeanPriorityWithSequence{
		Values: &priorities, Total: ptr(int64(len(priorities))), StartAt: ptr(int64(0)),
		MaxResults: ptr(int32(len(priorities))), IsLast: ptr(true), Self: &self,
	}
}

func nestedProjects(list []api.ProjectDetails, self string) *api.PageBeanProjectDetails {
	return &api.PageBeanProjectDetails{
		Values: &list, Total: ptr(int64(len(list))), StartAt: ptr(int64(0)),
		MaxResults: ptr(int32(len(list))), IsLast: ptr(true), Self: &self,
	}
}

func schemeAPI(one scheme, all map[int]metadata.Priority, origin string) api.PrioritySchemeWithPaginatedPrioritiesAndProjects {
	priorities := []api.PriorityWithSequence{}
	for n, id := range one.Priorities {
		number, _ := strconv.Atoi(id)
		if p, ok := all[number]; ok {
			priorities = append(priorities, priorityWithSequence(p, one.Default != nil && *one.Default == id, n+1, origin))
		}
	}
	list := []api.ProjectDetails{}
	for _, p := range one.Projects {
		list = append(list, projectDetails(p, origin))
	}
	isDefault := one.ID == usual
	self := origin + "/rest/api/3/priorityscheme/" + one.id()
	return api.PrioritySchemeWithPaginatedPrioritiesAndProjects{
		Id: one.id(), Name: one.Name, Description: &one.Description, DefaultPriorityId: one.Default,
		IsDefault: &isDefault, Default: &isDefault, Self: &self,
		Priorities: nestedPriorities(priorities, self+"/priorities"), Projects: nestedProjects(list, self+"/projects"),
	}
}

func pageSchemes(w http.ResponseWriter, r *http.Request, origin string, values []api.PrioritySchemeWithPaginatedPrioritiesAndProjects) error {
	startAt, maxResults, err := httpapi.Page(r.URL.Query(), 50, 100)
	if err != nil {
		return err
	}
	total := int64(len(values))
	part := httpapi.Slice(values, startAt, maxResults)
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(part), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanPrioritySchemeWithPaginatedPrioritiesAndProjects{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &part,
	})
	return nil
}

func pagePriorities(w http.ResponseWriter, r *http.Request, origin string, values []api.PriorityWithSequence) error {
	startAt, maxResults, err := httpapi.Page(r.URL.Query(), 50, 100)
	if err != nil {
		return err
	}
	total := int64(len(values))
	part := httpapi.Slice(values, startAt, maxResults)
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(part), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanPriorityWithSequence{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &part,
	})
	return nil
}

func pageProjects(w http.ResponseWriter, r *http.Request, origin string, values []api.Project) error {
	startAt, maxResults, err := httpapi.Page(r.URL.Query(), 50, 100)
	if err != nil {
		return err
	}
	total := int64(len(values))
	part := httpapi.Slice(values, startAt, maxResults)
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(part), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanProject{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &part,
	})
	return nil
}

func (s service) schemes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	all, err := readSchemes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	priorityIDs, err := queryIDs(q, "priorityId")
	if err != nil {
		return err
	}
	schemeIDs, err := queryIDs(q, "schemeId")
	if err != nil {
		return err
	}
	onlyDefault, err := httpapi.Bool(q, "onlyDefault")
	if err != nil {
		return err
	}
	name := strings.ToLower(q.Get("schemeName"))
	filtered := []scheme{}
	for _, one := range all {
		if len(schemeIDs) > 0 && !slices.Contains(schemeIDs, one.ID) {
			continue
		}
		if len(priorityIDs) > 0 {
			has := false
			for _, id := range one.Priorities {
				number, _ := strconv.Atoi(id)
				if slices.Contains(priorityIDs, int64(number)) {
					has = true
				}
			}
			if !has {
				continue
			}
		}
		if !strings.Contains(strings.ToLower(one.Name), name) || onlyDefault && one.ID != usual {
			continue
		}
		filtered = append(filtered, one)
	}
	slices.SortStableFunc(filtered, func(a, b scheme) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return int(a.ID - b.ID)
	})
	allPriorities, err := metadata.ReadPriorities(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	byID := map[int]metadata.Priority{}
	for _, p := range allPriorities {
		byID[p.ID] = p
	}
	origin := s.Origin(r)
	values := []api.PrioritySchemeWithPaginatedPrioritiesAndProjects{}
	for _, one := range filtered {
		values = append(values, schemeAPI(one, byID, origin))
	}
	return pageSchemes(w, r, origin, values)
}

func (s service) schemePriorities(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := schemeID(r)
	if err != nil {
		return err
	}
	all, err := readSchemes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	n := slices.IndexFunc(all, func(s scheme) bool { return s.ID == id })
	if n < 0 {
		return missingScheme
	}
	one := all[n]
	priorities, err := metadata.ReadPriorities(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	byID := map[int]metadata.Priority{}
	for _, p := range priorities {
		byID[p.ID] = p
	}
	origin := s.Origin(r)
	values := []api.PriorityWithSequence{}
	for seq, idText := range one.Priorities {
		number, _ := strconv.Atoi(idText)
		if p, ok := byID[number]; ok {
			values = append(values, priorityWithSequence(p, one.Default != nil && *one.Default == idText, seq+1, origin))
		}
	}
	return pagePriorities(w, r, origin, values)
}

func (s service) schemeProjects(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := schemeID(r)
	if err != nil {
		return err
	}
	all, err := readSchemes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	n := slices.IndexFunc(all, func(s scheme) bool { return s.ID == id })
	if n < 0 {
		return missingScheme
	}
	one := all[n]
	ids, err := queryIDs(r.URL.Query(), "projectId")
	if err != nil {
		return err
	}
	query := strings.ToLower(r.URL.Query().Get("query"))
	origin := s.Origin(r)
	values := []api.Project{}
	for _, p := range one.Projects {
		number, _ := strconv.ParseInt(p.ID, 10, 64)
		if len(ids) > 0 && !slices.Contains(ids, number) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(p.Key+" "+p.Name), query) {
			continue
		}
		project, err := projects.Read(r.Context(), s.DB, u, number)
		if err != nil {
			return err
		}
		if project != nil {
			values = append(values, project.API(origin, u))
		}
	}
	return pageProjects(w, r, origin, values)
}

func (s service) available(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := strconv.ParseInt(r.URL.Query().Get("schemeId"), 10, 64)
	if err != nil {
		return httpapi.Fail(http.StatusBadRequest, "schemeId must be a whole number.")
	}
	all, err := readSchemes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	n := slices.IndexFunc(all, func(s scheme) bool { return s.ID == id })
	if n < 0 {
		return missingScheme
	}
	one := all[n]
	exclude, err := queryIDs(r.URL.Query(), "exclude")
	if err != nil {
		return err
	}
	query := strings.ToLower(r.URL.Query().Get("query"))
	priorities, err := metadata.ReadPriorities(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	origin := s.Origin(r)
	values := []api.PriorityWithSequence{}
	for _, p := range priorities {
		text := strconv.Itoa(p.ID)
		if slices.Contains(one.Priorities, text) || slices.Contains(exclude, int64(p.ID)) || !strings.Contains(strings.ToLower(p.Name), query) {
			continue
		}
		values = append(values, priorityWithSequence(p, false, len(values)+1, origin))
	}
	return pagePriorities(w, r, origin, values)
}

var badDefaultPriority = field(http.StatusBadRequest, "defaultPriorityId", "Choose one of the priorities in the scheme.")

// inTheWay refuses a change because n issues have a priority that would be missing.
func inTheWay(n int) error {
	if n == 0 {
		return nil
	}
	return &httpapi.Error{Status: http.StatusBadRequest, Fields: map[string]string{"issues": strconv.Itoa(n)},
		Message: fmt.Sprintf("Issues with a priority that would no longer be offered: %d. First give them another priority.", n)}
}

// checkPriorities checks a list of priority IDs: at least one, each once, and all
// of them exist.
func checkPriorities(all []metadata.Priority, ids []int64, unknown error) error {
	if len(ids) == 0 {
		return field(http.StatusBadRequest, "priorityIds", "Name at least one priority.")
	}
	for n, id := range ids {
		if slices.Contains(ids[:n], id) {
			return field(http.StatusBadRequest, "priorityIds", "Name each priority once.")
		}
		if _, ok := metadata.FindPriority(all, strconv.FormatInt(id, 10), ""); !ok {
			return unknown
		}
	}
	return nil
}

func trashError(keys []string) error {
	slices.Sort(keys)
	list := strings.Join(keys, ", ")
	return &httpapi.Error{Status: http.StatusConflict, Message: "First restore these projects from the trash, or delete them for good: " + list + ".",
		Fields: map[string]string{"trash": list}}
}

type projectInfo struct {
	key     string
	trashed bool
	scheme  int64
}

// projectsByID says which projects exist, whether they are in the trash, and what
// scheme they have.
func projectsByID(ctx context.Context, tx pgx.Tx, ids []int64) (map[int64]projectInfo, error) {
	rows, err := tx.Query(ctx, "SELECT p.id, p.key, p.deleted_at IS NOT NULL, p.priority_scheme_id FROM projects p WHERE p.id = ANY($1)", ids)
	if err != nil {
		return nil, err
	}
	out := map[int64]projectInfo{}
	var id int64
	var info projectInfo
	if _, err := pgx.ForEachRow(rows, []any{&id, &info.key, &info.trashed, &info.scheme}, func() error {
		out[id] = info
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// issuesOutside says how many issues in these projects have a priority that is
// not in allowed.
func issuesOutside(ctx context.Context, tx pgx.Tx, viewer string, projectIDs, allowed []int64) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM issues i WHERE i.project_id = ANY($2)
		AND NOT (i.priority_id = ANY($3::integer[])) AND `+access.VisibleIssue("i", "$1"),
		viewer, projectIDs, allowed).Scan(&n)
	return n, err
}

func (s service) createScheme(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		details
		DefaultPriorityID *int64               `json:"defaultPriorityId"`
		PriorityIDs       []int64              `json:"priorityIds"`
		ProjectIDs        []int64              `json:"projectIds"`
		Mappings          *api.PriorityMapping `json:"mappings"`
	}](w, r, u)
	if err != nil {
		return err
	}
	if in.Name == nil {
		in.Name = new("")
	}
	errs := in.check(255, 4000)
	if in.Mappings != nil {
		errs["mappings"] = "Gidora doesn't change issues during a scheme edit."
	}
	if len(in.PriorityIDs) == 0 {
		errs["priorityIds"] = "Name at least one priority."
	}
	if in.DefaultPriorityID != nil && !slices.Contains(in.PriorityIDs, *in.DefaultPriorityID) {
		errs["defaultPriorityId"] = "Choose one of the priorities in the scheme."
	}
	for n, id := range in.ProjectIDs {
		if slices.Contains(in.ProjectIDs[:n], id) {
			errs["projectIds"] = "Name each project once."
		}
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	var id int64
	ctx := r.Context()
	err = s.change(ctx, u, func(tx pgx.Tx) error {
		all, err := metadata.ReadPriorities(ctx, tx, u.AccountID)
		if err != nil {
			return err
		}
		if err := checkPriorities(all, in.PriorityIDs, field(http.StatusBadRequest, "priorityIds", "A priority was not found.")); err != nil {
			return err
		}
		if len(in.ProjectIDs) > 0 {
			found, err := projectsByID(ctx, tx, in.ProjectIDs)
			if err != nil {
				return err
			}
			var trash []string
			for _, pid := range in.ProjectIDs {
				p, ok := found[pid]
				if !ok {
					return field(http.StatusBadRequest, "projectIds", "A project was not found.")
				}
				if p.trashed {
					trash = append(trash, p.key)
				}
			}
			if len(trash) > 0 {
				return trashError(trash)
			}
			n, err := issuesOutside(ctx, tx, u.AccountID, in.ProjectIDs, in.PriorityIDs)
			if err != nil {
				return err
			}
			if err := inTheWay(n); err != nil {
				return err
			}
		}
		if err := saved(tx.QueryRow(ctx, "INSERT INTO priority_schemes (name, description) VALUES ($1, coalesce($2, '')) RETURNING id", in.Name, in.Description).Scan(&id), http.StatusConflict); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO priority_scheme_items (scheme_id, priority_id) SELECT $1, unnest($2::integer[])", id, in.PriorityIDs); err != nil {
			return err
		}
		if in.DefaultPriorityID != nil {
			if _, err := tx.Exec(ctx, "UPDATE priority_schemes SET default_priority_id = $2 WHERE id = $1", id, *in.DefaultPriorityID); err != nil {
				return err
			}
		}
		if len(in.ProjectIDs) > 0 {
			if _, err := tx.Exec(ctx, "UPDATE projects SET priority_scheme_id = $2 WHERE id = ANY($1)", in.ProjectIDs, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	idText := strconv.FormatInt(id, 10)
	httpapi.JSON(w, http.StatusCreated, api.PrioritySchemeId{Id: &idText})
	return nil
}

type changes struct {
	IDs []int64 `json:"ids"`
}

type updateIn struct {
	details
	DefaultPriorityID *int64               `json:"defaultPriorityId"`
	Mappings          *api.PriorityMapping `json:"mappings"`
	Priorities        *struct {
		Add    *changes `json:"add"`
		Remove *changes `json:"remove"`
	} `json:"priorities"`
	Projects *struct {
		Add    *changes `json:"add"`
		Remove *changes `json:"remove"`
	} `json:"projects"`
}

func idsOf(c *changes) []int64 {
	if c == nil {
		return nil
	}
	return c.IDs
}

// updateScheme keeps what the request leaves out.
func (s service) updateScheme(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := schemeID(r)
	if err != nil {
		return err
	}
	in, err := decode[updateIn](w, r, u)
	if err != nil {
		return err
	}
	errs := in.check(255, 4000)
	if in.Mappings != nil {
		errs["mappings"] = "Gidora doesn't change issues during a scheme edit."
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	ctx := r.Context()
	err = s.change(ctx, u, func(tx pgx.Tx) error {
		on, err := findScheme(ctx, tx, u.AccountID, id)
		if err != nil {
			return err
		}
		all, err := metadata.ReadPriorities(ctx, tx, u.AccountID)
		if err != nil {
			return err
		}
		existing := []int64{}
		for _, text := range on.Priorities {
			number, _ := strconv.Atoi(text)
			existing = append(existing, int64(number))
		}
		addPriorities := idsOf(nil)
		removePriorities := idsOf(nil)
		if in.Priorities != nil {
			addPriorities, removePriorities = idsOf(in.Priorities.Add), idsOf(in.Priorities.Remove)
		}
		addProjects, removeProjects := idsOf(nil), idsOf(nil)
		if in.Projects != nil {
			addProjects, removeProjects = idsOf(in.Projects.Add), idsOf(in.Projects.Remove)
		}
		// Priorities must exist, and only those in the scheme can leave it.
		for _, id := range append(slices.Clone(addPriorities), removePriorities...) {
			if _, ok := metadata.FindPriority(all, strconv.FormatInt(id, 10), ""); !ok {
				return field(http.StatusBadRequest, "priorities", "A priority was not found.")
			}
		}
		for n, id := range addPriorities {
			if slices.Contains(addPriorities[:n], id) || slices.Contains(existing, id) {
				return field(http.StatusBadRequest, "priorities", "Name priorities that aren't in this scheme, each once.")
			}
		}
		for n, id := range removePriorities {
			if slices.Contains(removePriorities[:n], id) || !slices.Contains(existing, id) {
				return field(http.StatusBadRequest, "priorities", "Name priorities of this scheme, each once.")
			}
		}
		for _, id := range addPriorities {
			if slices.Contains(removePriorities, id) {
				return field(http.StatusBadRequest, "priorities", "A priority can't be added and removed at once.")
			}
		}
		final := slices.DeleteFunc(slices.Clone(existing), func(id int64) bool { return slices.Contains(removePriorities, id) })
		final = append(final, addPriorities...)
		if len(removePriorities) > 0 {
			if err := access.InTrash(ctx, tx, "p.priority_scheme_id = $1 AND EXISTS (SELECT 1 FROM issues i WHERE i.project_id = p.id AND i.priority_id = ANY($2::integer[]))", on.ID, removePriorities); err != nil {
				return err
			}
		}
		if len(final) == 0 {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM issues i JOIN projects p ON p.id = i.project_id
				WHERE p.priority_scheme_id = $2 AND `+access.VisibleIssue("i", "$1"), u.AccountID, on.ID).Scan(&n); err != nil {
				return err
			}
			return &httpapi.Error{Status: http.StatusBadRequest, Fields: map[string]string{"issues": strconv.Itoa(n), "schemes": on.Name},
				Message: "The scheme needs at least one priority. First add another one."}
		}
		if len(removePriorities) > 0 {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM issues i JOIN projects p ON p.id = i.project_id
				WHERE p.priority_scheme_id = $2 AND i.priority_id = ANY($3::integer[]) AND `+access.VisibleIssue("i", "$1"),
				u.AccountID, on.ID, removePriorities).Scan(&n); err != nil {
				return err
			}
			if err := inTheWay(n); err != nil {
				return err
			}
		}
		// Projects must exist, not be in the trash, and be where they should be.
		requested := append(slices.Clone(addProjects), removeProjects...)
		found := map[int64]projectInfo{}
		if len(requested) > 0 {
			var err error
			if found, err = projectsByID(ctx, tx, requested); err != nil {
				return err
			}
			var trash []string
			for _, pid := range requested {
				p, ok := found[pid]
				if !ok {
					return field(http.StatusBadRequest, "projects", "A project was not found.")
				}
				if p.trashed {
					trash = append(trash, p.key)
				}
			}
			if len(trash) > 0 {
				return trashError(trash)
			}
		}
		for n, pid := range addProjects {
			if slices.Contains(addProjects[:n], pid) || slices.Contains(removeProjects, pid) {
				return field(http.StatusBadRequest, "projects", "Name each project once.")
			}
			if found[pid].scheme == on.ID {
				return field(http.StatusBadRequest, "projects", "A project is in this scheme already.")
			}
		}
		for n, pid := range removeProjects {
			if slices.Contains(removeProjects[:n], pid) {
				return field(http.StatusBadRequest, "projects", "Name each project once.")
			}
			if on.ID == usual {
				return field(http.StatusBadRequest, "projects", "Projects of the default scheme can't be removed.")
			}
			if found[pid].scheme != on.ID {
				return field(http.StatusBadRequest, "projects", "A project isn't in this scheme.")
			}
		}
		if len(addProjects) > 0 {
			n, err := issuesOutside(ctx, tx, u.AccountID, addProjects, final)
			if err != nil {
				return err
			}
			if err := inTheWay(n); err != nil {
				return err
			}
		}
		if len(removeProjects) > 0 {
			var defaults []int64
			if err := tx.QueryRow(ctx, "SELECT coalesce(array_agg(priority_id), '{}') FROM priority_scheme_items WHERE scheme_id = $1", usual).Scan(&defaults); err != nil {
				return err
			}
			n, err := issuesOutside(ctx, tx, u.AccountID, removeProjects, defaults)
			if err != nil {
				return err
			}
			if err := inTheWay(n); err != nil {
				return err
			}
		}
		defaultID := int64(0)
		if on.Default != nil {
			number, _ := strconv.ParseInt(*on.Default, 10, 64)
			defaultID = number
		}
		if in.DefaultPriorityID != nil {
			if !slices.Contains(final, *in.DefaultPriorityID) {
				return badDefaultPriority
			}
			defaultID = *in.DefaultPriorityID
		} else if !slices.Contains(final, defaultID) {
			defaultID = 0
		}
		var defPtr *int64
		if defaultID != 0 {
			defPtr = &defaultID
		}
		if len(removePriorities) > 0 {
			if _, err := tx.Exec(ctx, "DELETE FROM priority_scheme_items WHERE scheme_id = $1 AND priority_id = ANY($2::integer[])", on.ID, removePriorities); err != nil {
				return err
			}
		}
		if len(addPriorities) > 0 {
			if _, err := tx.Exec(ctx, "INSERT INTO priority_scheme_items (scheme_id, priority_id) SELECT $1, unnest($2::integer[])", on.ID, addPriorities); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE priority_schemes SET name = coalesce($2, name), description = coalesce($3, description),
			default_priority_id = $4 WHERE id = $1`, on.ID, in.Name, in.Description, defPtr); err != nil {
			return saved(err, http.StatusBadRequest)
		}
		if len(removeProjects) > 0 {
			if _, err := tx.Exec(ctx, "UPDATE projects SET priority_scheme_id = $2 WHERE id = ANY($1)", removeProjects, usual); err != nil {
				return err
			}
		}
		if len(addProjects) > 0 {
			if _, err := tx.Exec(ctx, "UPDATE projects SET priority_scheme_id = $2 WHERE id = ANY($1)", addProjects, on.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s service) deleteScheme(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := schemeID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = s.change(ctx, u, func(tx pgx.Tx) error {
		on, err := findScheme(ctx, tx, u.AccountID, id)
		if err != nil {
			return err
		}
		if on.ID == usual {
			return httpapi.Fail(http.StatusBadRequest, "The default priority scheme can't be deleted.")
		}
		if len(on.Projects) > 0 {
			return httpapi.Fail(http.StatusBadRequest, "Projects use this scheme. First choose another one for them.")
		}
		if err := access.InTrash(ctx, tx, "p.priority_scheme_id = $1", on.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM priority_schemes WHERE id = $1", on.ID)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
