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
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/notifications"
	"github.com/occupysaas/gidora/internal/projects"
)

const (
	notificationPath = "/rest/api/3/notificationscheme"
	// The scheme that new projects start with.
	usualNotifications = 1
	// How many recipients a scheme can have in all its events together.
	mostLines = 1000
)

var (
	noNotifications      = httpapi.Fail(http.StatusNotFound, "The notification scheme was not found.")
	notificationAdmins   = httpapi.Fail(http.StatusForbidden, "Only server administrators can manage notification schemes.")
	staleNotifications   = httpapi.Fail(http.StatusConflict, "The notification scheme changed. Read it again.")
	tooManyNotifications = refuseLine("A scheme can have up to 1,000 recipients.")
)

// NotificationRoutes adds the operations for notification schemes. Projects
// choose one with the update of the project.
func NotificationRoutes(mux *http.ServeMux, a *auth.Service, p *projects.Service) {
	s := service{a, p}
	const one = notificationPath + "/{id}"
	for pattern, h := range map[string]func(http.ResponseWriter, *http.Request, auth.User) error{
		"GET /rest/api/3/events":                           s.events,
		"GET " + notificationPath:                          s.notificationSchemes,
		"POST " + notificationPath:                         s.createNotifications,
		"GET " + notificationPath + "/project":             s.notificationProjects,
		"GET " + one:                                       s.notificationScheme,
		"PUT " + one:                                       s.updateNotifications,
		"DELETE " + one:                                    s.deleteNotifications,
		"PUT " + one + "/notification":                     s.addNotifications,
		"DELETE " + one + "/notification/{notificationId}": s.removeNotification,
		"GET /rest/api/3/project/{projectIdOrKey}/notificationscheme": s.projectNotifications,
	} {
		mux.HandleFunc(pattern, a.Require(h))
	}
}

func refuseLine(message string) error {
	return httpapi.Invalid(map[string]string{"notificationSchemeEvents": message})
}

func (s service) events(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return notificationAdmins
	}
	out := []api.IssueEvent{}
	for _, e := range notifications.SchemeEvents {
		out = append(out, api.IssueEvent{Id: &e.ID, Name: &e.Name})
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// managed is SQL for whether the viewer $1 administers the project p.
const managed = `(p.id IN (SELECT visible_projects($1)) AND (EXISTS (SELECT 1 FROM users a WHERE a.account_id = $1 AND a.active AND a.administrator)
	OR EXISTS (SELECT 1 FROM project_permissions g WHERE g.project_id = p.id AND g.account_id = $1 AND g.permission = 'ADMINISTER_PROJECTS')))`

// readNotifications returns the schemes that u may see, all or those with these
// IDs: server administrators see every scheme, and others the schemes of the
// projects that they administer. It also names only those projects.
func (s service) readNotifications(ctx context.Context, db metadata.Querier, r *http.Request, u auth.User, ids, projects []int64) ([]api.NotificationScheme, error) {
	rows, err := db.Query(ctx, `SELECT s.id, s.name, s.description, s.version, s.id = $4,
			ARRAY(SELECT p.id FROM projects p WHERE p.notification_scheme_id = s.id AND `+managed+` ORDER BY p.id)
		FROM notification_schemes s
		WHERE ($2::bigint[] IS NULL OR s.id = ANY($2))
			AND ($3::bigint[] IS NULL OR EXISTS (SELECT 1 FROM projects p WHERE p.notification_scheme_id = s.id AND p.id = ANY($3) AND `+managed+`))
			AND (EXISTS (SELECT 1 FROM users WHERE account_id = $1 AND active AND administrator)
				OR EXISTS (SELECT 1 FROM projects p WHERE p.notification_scheme_id = s.id AND `+managed+`))
		ORDER BY s.id = $4 DESC, lower(s.name)`, u.AccountID, ids, projects, usualNotifications)
	if err != nil {
		return nil, err
	}
	base := s.auth.Origin(r) + notificationPath
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v api.NotificationScheme, err error) {
		used := []int64{}
		err = row.Scan(&v.Id, &v.Name, &v.Description, &v.Version, &v.Default, &used)
		if err == nil {
			v.Self, v.Projects = new(fmt.Sprintf("%s/%d", base, *v.Id)), &used
		}
		return v, err
	})
	if err != nil {
		return nil, err
	}
	return out, s.readLines(ctx, db, r, u, out)
}

// readLines adds the events to schemes that u may see, if the request wants them.
func (s service) readLines(ctx context.Context, db metadata.Querier, r *http.Request, u auth.User, schemes []api.NotificationScheme) error {
	parts := strings.Split(r.URL.Query().Get("expand"), ",")
	wants := func(part string) bool { return slices.Contains(parts, part) || slices.Contains(parts, "all") }
	if !slices.ContainsFunc([]string{"notificationSchemeEvents", "field", "group", "projectRole", "user"}, wants) {
		return nil
	}
	at, ids := map[int64]int{}, []int64{}
	for i, v := range schemes {
		at[*v.Id] = i
		ids = append(ids, *v.Id)
		schemes[i].NotificationSchemeEvents = &[]api.NotificationSchemeEvent{}
	}
	order, names := []int64{}, map[int64]string{}
	for _, e := range notifications.SchemeEvents {
		order = append(order, e.ID)
		names[e.ID] = e.Name
	}
	rows, err := db.Query(ctx, `SELECT l.scheme_id, l.event, l.id, l.kind, coalesce(l.role_id, 0), coalesce(r.name, ''), coalesce(l.group_id::text, ''), coalesce(g.name, ''),
			coalesce(l.account_id, ''), coalesce(l.field_id, 0), coalesce(f.name, ''), coalesce(f.kind, ''), coalesce(f.trashed, false)
		FROM notification_lines l LEFT JOIN roles r ON r.id = l.role_id LEFT JOIN groups g ON g.id = l.group_id LEFT JOIN custom_fields f ON f.id = l.field_id
		WHERE l.scheme_id = ANY($1) ORDER BY l.scheme_id, array_position($2::bigint[], l.event), l.id`, ids, order)
	if err != nil {
		return err
	}
	type found struct {
		scheme, event, id, role, field                               int64
		kind, roleName, group, groupName, account, fieldName, format string
		trashed                                                      bool
	}
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (l found, err error) {
		return l, row.Scan(&l.scheme, &l.event, &l.id, &l.kind, &l.role, &l.roleName, &l.group, &l.groupName, &l.account, &l.field, &l.fieldName, &l.format, &l.trashed)
	})
	if err != nil {
		return err
	}
	people := map[string]auth.User{}
	if wants("user") {
		accounts := []string{}
		for _, l := range lines {
			accounts = append(accounts, l.account)
		}
		rows, err := db.Query(ctx, "SELECT "+auth.Columns+" FROM users u WHERE u.account_id = ANY($1) AND u.account_id IN (SELECT visible_users($2))", accounts, u.AccountID)
		if err != nil {
			return err
		}
		known, err := pgx.CollectRows(rows, auth.ScanUser)
		if err != nil {
			return err
		}
		for _, person := range known {
			people[person.AccountID] = person
		}
	}
	origin := s.auth.Origin(r)
	for _, l := range lines {
		list := schemes[at[l.scheme]].NotificationSchemeEvents
		if n := len(*list); n == 0 || *(*list)[n-1].Event.Id != l.event {
			*list = append(*list, api.NotificationSchemeEvent{Event: &api.NotificationEvent{Id: &l.event, Name: new(names[l.event])}, Notifications: &[]api.EventNotification{}})
		}
		line := api.EventNotification{Id: &l.id, NotificationType: new(api.EventNotificationNotificationType(l.kind))}
		switch {
		case l.role != 0:
			line.Parameter = new(strconv.FormatInt(l.role, 10))
			line.Recipient = line.Parameter
			if wants("projectRole") {
				line.ProjectRole = &api.ProjectRole{Id: &l.role, Name: &l.roleName, Self: new(fmt.Sprintf("%s/rest/api/3/role/%d", origin, l.role))}
			}
		case l.group != "":
			line.Parameter, line.Recipient = &l.groupName, &l.group
			if wants("group") {
				line.Group = &api.GroupName{GroupId: &l.group, Name: &l.groupName, Self: new(origin + "/rest/api/3/group?groupId=" + l.group)}
			}
		case l.account != "":
			line.Parameter, line.Recipient = &l.account, &l.account
			if person, ok := people[l.account]; ok {
				v := person.API(origin, u)
				line.User = &api.UserDetails{AccountId: v.AccountId, AccountType: new(string(*v.AccountType)), DisplayName: v.DisplayName, Active: v.Active, Self: v.Self}
			}
		case l.field != 0:
			field := fields.Field{ID: l.field, Name: l.fieldName, Kind: l.format}
			line.Parameter = new(field.Key())
			line.Recipient = line.Parameter
			// A field in the trash tells nobody, so it has no details.
			if wants("field") && !l.trashed {
				line.Field = new(field.Details())
			}
		}
		event := (*list)[len(*list)-1].Notifications
		*event = append(*event, line)
	}
	return nil
}

// idList reads a parameter that can be there several times. Nil means that it isn't.
func idList(q url.Values, name string) ([]int64, error) {
	var out []int64
	for _, text := range q[name] {
		id, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, httpapi.Fail(http.StatusBadRequest, name+" must be a number.")
		}
		out = append(out, id)
	}
	return out, nil
}

func (s service) notificationSchemes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	start, size, err := httpapi.Page(q, 50, 50)
	if err != nil {
		return err
	}
	ids, err := idList(q, "id")
	if err != nil {
		return err
	}
	used, err := idList(q, "projectId")
	if err != nil {
		return err
	}
	only, err := httpapi.Bool(q, "onlyDefault")
	if err != nil {
		return err
	}
	if only {
		if ids != nil && !slices.Contains(ids, usualNotifications) {
			ids = []int64{}
		} else {
			ids = []int64{usualNotifications}
		}
	}
	var all []api.NotificationScheme
	if err := s.snapshot(r.Context(), func(tx pgx.Tx) (err error) {
		all, err = s.readNotifications(r.Context(), tx, r, u, ids, used)
		return err
	}); err != nil {
		return err
	}
	page, total := append([]api.NotificationScheme{}, httpapi.Slice(all, start, size)...), int64(len(all))
	self, next, last := httpapi.PageLinks(r, s.auth.Origin(r), start, size, len(page), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanNotificationScheme{Self: self, NextPage: next, IsLast: last, StartAt: &start, MaxResults: &size, Total: &total, Values: &page})
	return nil
}

func (s service) notificationProjects(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	start, size, err := httpapi.Page(q, 50, 50)
	if err != nil {
		return err
	}
	ids, err := idList(q, "notificationSchemeId")
	if err != nil {
		return err
	}
	used, err := idList(q, "projectId")
	if err != nil {
		return err
	}
	rows, err := s.auth.DB.Query(r.Context(), `SELECT p.notification_scheme_id::text, p.id::text FROM projects p
		WHERE ($2::bigint[] IS NULL OR p.notification_scheme_id = ANY($2)) AND ($3::bigint[] IS NULL OR p.id = ANY($3)) AND `+managed+`
		ORDER BY p.id`, u.AccountID, ids, used)
	if err != nil {
		return err
	}
	type mapping = api.NotificationSchemeAndProjectMappingJsonBean
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (m mapping, err error) {
		return m, row.Scan(&m.NotificationSchemeId, &m.ProjectId)
	})
	if err != nil {
		return err
	}
	page, total := append([]mapping{}, httpapi.Slice(all, start, size)...), int64(len(all))
	self, next, last := httpapi.PageLinks(r, s.auth.Origin(r), start, size, len(page), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanNotificationSchemeAndProjectMappingJsonBean{Self: self, NextPage: next, IsLast: last, StartAt: &start, MaxResults: &size, Total: &total, Values: &page})
	return nil
}

func (s service) notificationScheme(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.answerNotifications(w, r, u, func(pgx.Tx) (int64, error) { return pathID(r, "id"), nil })
}

// projectNotifications returns the scheme of a project to those who administer it.
func (s service) projectNotifications(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	return s.answerNotifications(w, r, u, func(tx pgx.Tx) (id int64, err error) {
		if _, err := administered(r.Context(), tx, u, p.ID); err != nil {
			return 0, err
		}
		return id, tx.QueryRow(r.Context(), "SELECT notification_scheme_id FROM projects WHERE id = $1 AND id IN (SELECT visible_projects($2))", p.ID, u.AccountID).Scan(&id)
	})
}

func (s service) answerNotifications(w http.ResponseWriter, r *http.Request, u auth.User, which func(pgx.Tx) (int64, error)) error {
	var out api.NotificationScheme
	err := s.snapshot(r.Context(), func(tx pgx.Tx) error {
		id, err := which(tx)
		if err != nil {
			return err
		}
		found, err := s.readNotifications(r.Context(), tx, r, u, []int64{id}, nil)
		if err == nil && len(found) == 0 {
			err = noNotifications
		}
		if err == nil {
			out = found[0]
		}
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// writeNotifications is write with the texts for these schemes.
func (s service) writeNotifications(ctx context.Context, u auth.User, do func(pgx.Tx) error) error {
	err := s.write(ctx, u, do)
	if errors.Is(err, adminsOnly) {
		return notificationAdmins
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "notification_schemes_name" {
		return httpapi.Invalid(map[string]string{"name": "Another notification scheme uses this name."})
	}
	return err
}

// lockNotifications takes the scheme after the groups, roles and fields that a
// change of it names, like a project that chooses the scheme.
func lockNotifications(ctx context.Context, tx pgx.Tx, id int64, version *int64) error {
	var now int64
	err := tx.QueryRow(ctx, "SELECT version FROM notification_schemes WHERE id = $1 FOR UPDATE", id).Scan(&now)
	if errors.Is(err, pgx.ErrNoRows) {
		return noNotifications
	}
	if err == nil && version != nil && *version != now {
		return staleNotifications
	}
	return err
}

// line is someone to tell about an event, as it is stored.
type line struct {
	event, role, field   int64
	kind, group, account string
}

// holders maps the published recipients that name someone to the holders of
// permissions, which resolve finds and locks. The others need no parameter.
var holders = map[string]string{
	"User": "user", "Group": "group", "ProjectRole": "projectRole", "UserCustomField": "userCustomField",
	"CurrentAssignee": "", "Reporter": "", "ProjectLead": "", "AllWatchers": "",
}

// resolveLines checks what a request says about events, each recipient once.
func resolveLines(ctx context.Context, tx pgx.Tx, in []api.NotificationSchemeEventDetails) ([]line, error) {
	var out []line
	var grants []api.PermissionGrant
	var named []int
	for _, e := range in {
		id, err := strconv.ParseInt(text(e.Event.Id), 10, 64)
		if err != nil || !slices.ContainsFunc(notifications.SchemeEvents, func(known notifications.SchemeEvent) bool { return known.ID == id }) {
			return nil, refuseLine("Choose one of the events that this server has.")
		}
		if e.Notifications == nil {
			continue
		}
		for _, n := range *e.Notifications {
			kind := text(n.NotificationType)
			holder, ok := holders[kind]
			if !ok {
				return nil, refuseLine("The recipient must be a CurrentAssignee, Reporter, ProjectLead, AllWatchers, User, Group, ProjectRole or UserCustomField.")
			}
			if (holder == "") != (text(n.Parameter) == "") {
				return nil, refuseLine("Send a parameter for a person, group, role or field, and only for these.")
			}
			if holder != "" {
				named = append(named, len(out))
				// Any permission that all of these holders can have.
				grants = append(grants, api.PermissionGrant{Permission: new(string(access.EditIssues)), Holder: &api.PermissionHolder{Type: holder, Parameter: n.Parameter}})
			}
			out = append(out, line{event: id, kind: kind})
			if len(out) > mostLines {
				return nil, tooManyNotifications
			}
		}
	}
	found, err := resolve(ctx, tx, grants)
	var refused *httpapi.Error
	if errors.As(err, &refused) && refused.Fields["permissions"] != "" {
		return nil, refuseLine(refused.Fields["permissions"])
	}
	if err != nil {
		return nil, err
	}
	for i, g := range found {
		l := &out[named[i]]
		l.role, l.group, l.account, l.field = g.role, g.group, g.account, g.field
	}
	seen := map[line]bool{}
	for _, l := range out {
		if seen[l] {
			return nil, refuseLine("Send each recipient of an event only once.")
		}
		seen[l] = true
	}
	return out, nil
}

func (l line) insert(ctx context.Context, tx pgx.Tx, scheme int64) error {
	if l.field != 0 {
		// A line with a field in the trash may stay, but can't be added.
		var active bool
		if err := tx.QueryRow(ctx, "SELECT NOT trashed FROM custom_fields WHERE id = $1", l.field).Scan(&active); err != nil {
			return err
		}
		if !active {
			return refuseLine("Choose an active people field.")
		}
	}
	done, err := tx.Exec(ctx, `INSERT INTO notification_lines (scheme_id, event, kind, role_id, group_id, account_id, field_id)
		VALUES ($1, $2, $3, nullif($4::bigint, 0), nullif($5::text, '')::uuid, nullif($6::text, ''), nullif($7::bigint, 0))
		ON CONFLICT ON CONSTRAINT notification_lines_once DO NOTHING`, scheme, l.event, l.kind, l.role, l.group, l.account, l.field)
	if err == nil && done.RowsAffected() == 0 {
		return refuseLine("The event has this recipient already.")
	}
	return err
}

// replaceLines gives the locked scheme exactly these lines. Those that stay keep their IDs.
func replaceLines(ctx context.Context, tx pgx.Tx, scheme int64, want []line) error {
	missing := map[line]bool{}
	for _, l := range want {
		missing[l] = true
	}
	rows, err := tx.Query(ctx, `SELECT id, event, kind, coalesce(role_id, 0), coalesce(group_id::text, ''), coalesce(account_id, ''), coalesce(field_id, 0)
		FROM notification_lines WHERE scheme_id = $1`, scheme)
	if err != nil {
		return err
	}
	gone := []int64{}
	var id int64
	var l line
	if _, err := pgx.ForEachRow(rows, []any{&id, &l.event, &l.kind, &l.role, &l.group, &l.account, &l.field}, func() error {
		if !missing[l] {
			gone = append(gone, id)
		}
		delete(missing, l)
		return nil
	}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM notification_lines WHERE id = ANY($1)", gone); err != nil {
		return err
	}
	for _, l := range want {
		if missing[l] {
			if err := l.insert(ctx, tx, scheme); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkDescription(description *string) error {
	if utf8.RuneCountInString(text(description)) > 4000 {
		return httpapi.Invalid(map[string]string{"description": "Enter up to 4,000 characters."})
	}
	return nil
}

func (s service) createNotifications(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return notificationAdmins
	}
	in, err := httpapi.Read[api.CreateNotificationSchemeDetails](w, r)
	if err != nil {
		return err
	}
	if err := errors.Join(checkName(in.Name), checkDescription(in.Description)); err != nil {
		return err
	}
	var events []api.NotificationSchemeEventDetails
	if in.NotificationSchemeEvents != nil {
		events = *in.NotificationSchemeEvents
	}
	var id int64
	err = s.writeNotifications(r.Context(), u, func(tx pgx.Tx) error {
		lines, err := resolveLines(r.Context(), tx, events)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), "INSERT INTO notification_schemes (name, description) VALUES ($1, $2) RETURNING id", in.Name, text(in.Description)).Scan(&id); err != nil {
			return err
		}
		return replaceLines(r.Context(), tx, id, lines)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, api.NotificationSchemeId{Id: new(strconv.FormatInt(id, 10))})
	return nil
}

// updateNotifications also takes a version and all events, which the published
// operation doesn't have, so that the app saves a whole scheme or nothing.
func (s service) updateNotifications(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return notificationAdmins
	}
	in, err := httpapi.Read[struct {
		Name        *string                               `json:"name"`
		Description *string                               `json:"description"`
		Version     *int64                                `json:"version"`
		Events      *[]api.NotificationSchemeEventDetails `json:"notificationSchemeEvents"`
	}](w, r)
	if err != nil {
		return err
	}
	if in.Name != nil {
		if err := checkName(in.Name); err != nil {
			return err
		}
	}
	if err := checkDescription(in.Description); err != nil {
		return err
	}
	return s.changeNotifications(w, r, u, in.Version, in.Events, func(tx pgx.Tx, id int64, lines []line) error {
		if in.Events != nil {
			if err := replaceLines(r.Context(), tx, id, lines); err != nil {
				return err
			}
		}
		_, err := tx.Exec(r.Context(), "UPDATE notification_schemes SET name = coalesce($2, name), description = coalesce($3, description) WHERE id = $1", id, in.Name, in.Description)
		return err
	})
}

func (s service) addNotifications(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return notificationAdmins
	}
	in, err := httpapi.Read[struct {
		Version *int64                                `json:"version"`
		Events  *[]api.NotificationSchemeEventDetails `json:"notificationSchemeEvents"`
	}](w, r)
	if err != nil {
		return err
	}
	return s.changeNotifications(w, r, u, in.Version, in.Events, func(tx pgx.Tx, id int64, lines []line) error {
		if len(lines) == 0 {
			return refuseLine("Send at least one event with a recipient.")
		}
		for _, l := range lines {
			if err := l.insert(r.Context(), tx, id); err != nil {
				return err
			}
		}
		var count int
		err := tx.QueryRow(r.Context(), "SELECT count(*) FROM notification_lines WHERE scheme_id = $1", id).Scan(&count)
		if err == nil && count > mostLines {
			err = tooManyNotifications
		}
		return err
	})
}

func (s service) removeNotification(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.changeNotifications(w, r, u, nil, nil, func(tx pgx.Tx, id int64, _ []line) error {
		done, err := tx.Exec(r.Context(), "DELETE FROM notification_lines WHERE scheme_id = $1 AND id = $2", id, pathID(r, "notificationId"))
		if err == nil && done.RowsAffected() == 0 {
			err = httpapi.Fail(http.StatusNotFound, "The scheme has no such notification.")
		}
		return err
	})
}

func (s service) changeNotifications(w http.ResponseWriter, r *http.Request, u auth.User, version *int64, events *[]api.NotificationSchemeEventDetails, do func(pgx.Tx, int64, []line) error) error {
	id := pathID(r, "id")
	err := s.writeNotifications(r.Context(), u, func(tx pgx.Tx) error {
		var lines []line
		if events != nil {
			var err error
			if lines, err = resolveLines(r.Context(), tx, *events); err != nil {
				return err
			}
		}
		if err := lockNotifications(r.Context(), tx, id, version); err != nil {
			return err
		}
		if err := do(tx, id, lines); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), "UPDATE notification_schemes SET version = version + 1 WHERE id = $1", id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// deleteNotifications answers 400 for a scheme that must stay, as documented.
func (s service) deleteNotifications(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id := pathID(r, "id")
	err := s.writeNotifications(r.Context(), u, func(tx pgx.Tx) error {
		if err := lockNotifications(r.Context(), tx, id, nil); err != nil {
			return err
		}
		if id == usualNotifications {
			return httpapi.Fail(http.StatusBadRequest, "Keep the default notification scheme.")
		}
		// Whoever gives a project this scheme locks it first, so this sees every use.
		var used bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM projects
			WHERE notification_scheme_id = $1 AND id IN (SELECT visible_projects($2)))`, id, u.AccountID).Scan(&used); err != nil {
			return err
		}
		if used {
			return httpapi.Fail(http.StatusBadRequest, "First choose another notification scheme for the projects that use this one.")
		}
		err := access.InTrash(r.Context(), tx, "p.notification_scheme_id = $1", id)
		var kept *httpapi.Error
		if errors.As(err, &kept) {
			return &httpapi.Error{Status: http.StatusBadRequest, Message: kept.Message, Fields: kept.Fields}
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), "DELETE FROM notification_schemes WHERE id = $1", id)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
