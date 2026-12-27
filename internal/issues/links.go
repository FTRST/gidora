package issues

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/notifications"
)

// maxLinks is how many links on one issue a person can see and still add another.
const maxLinks = 200

// LinkRoutes adds the operations on links between issues.
func (s *Service) LinkRoutes(mux *http.ServeMux) {
	const path = "/rest/api/3/issueLink"
	mux.HandleFunc("POST "+path, s.Auth.Require(s.addLink))
	mux.HandleFunc("GET "+path+"/{linkId}", s.Auth.Require(s.getLink))
	mux.HandleFunc("DELETE "+path+"/{linkId}", s.Auth.Require(s.removeLink))
}

var (
	errLinkNotFound = httpapi.Fail(http.StatusNotFound, "The link was not found.")
	errLinkType     = httpapi.Fail(http.StatusNotFound, "The kind of link was not found.")
	// As published. Both issues are visible, so this hides nothing.
	errMayNotLink = httpapi.Fail(http.StatusNotFound, "You don’t have permission to link these issues.")
	errSameIssue  = httpapi.Fail(http.StatusBadRequest, "An issue can't be linked to itself.")
	errTooMany    = httpapi.Fail(http.StatusRequestEntityTooLarge, fmt.Sprintf("An issue can have at most %d links.", maxLinks))
)

type link struct {
	id                  int64
	kind                metadata.LinkType
	source, destination issue
}

// links returns the links of which viewer can see both issues. Nothing else may
// read links for people. where is about the link l, and arg is $1 in it.
func links(ctx context.Context, db metadata.Querier, viewer auth.User, where string, arg any) ([]link, error) {
	rows, err := db.Query(ctx, `SELECT l.id, t.id, t.name, t.inward, t.outward, l.source_id, l.destination_id
		FROM issue_links l JOIN issue_link_types t ON t.id = l.type_id WHERE `+where+` ORDER BY lower(t.name), l.id`, arg)
	if err != nil {
		return nil, err
	}
	var ids []int64
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (l link, err error) {
		err = row.Scan(&l.id, &l.kind.ID, &l.kind.Name, &l.kind.Inward, &l.kind.Outward, &l.source.id, &l.destination.id)
		ids = append(ids, l.source.id, l.destination.id)
		return l, err
	})
	if err != nil || len(all) == 0 {
		return nil, err
	}
	visible, err := List(ctx, db, viewer, "AND i.id = ANY($2)", ids)
	if err != nil {
		return nil, err
	}
	byID := map[int64]issue{}
	for _, i := range visible {
		byID[i.id] = i
	}
	shown := all[:0]
	for _, l := range all {
		source, seen := byID[l.source.id]
		destination, too := byID[l.destination.id]
		if seen && too {
			shown = append(shown, link{l.id, l.kind, source, destination})
		}
	}
	return shown, nil
}

func linkByID(ctx context.Context, db metadata.Querier, viewer auth.User, id int64) (link, error) {
	found, err := links(ctx, db, viewer, "l.id = $1", id)
	if err != nil {
		return link{}, err
	}
	if len(found) == 0 {
		return link{}, errLinkNotFound
	}
	return found[0], nil
}

func linkSelf(origin string, id int64) string {
	return fmt.Sprintf("%s/rest/api/3/issueLink/%d", origin, id)
}

// linked returns what a link says about the issue at one of its ends.
func (i issue) linked(origin string) api.LinkedIssue {
	kind, status := i.kind.API(origin), i.status.API(origin)
	priority := metadata.PriorityAPI(metadata.ByID(metadata.Priorities, i.priorityID), origin)
	return api.LinkedIssue{Id: new(strconv.FormatInt(i.id, 10)), Key: new(i.key()), Self: new(selfLink(origin, i.id)),
		Fields: &api.Fields{Summary: &i.summary, Status: &status, Priority: &priority, Issuetype: &kind}}
}

// linkEnds returns the links of the issue with this ID, each with the other end.
func linkEnds(all []link, id int64, origin string) *[]api.IssueLinkEnd {
	ends := []api.IssueLinkEnd{}
	for _, l := range all {
		end := api.IssueLinkEnd{Id: strconv.FormatInt(l.id, 10), Self: linkSelf(origin, l.id), Type: l.kind.API(origin)}
		switch id {
		case l.source.id:
			end.OutwardIssue = new(l.destination.linked(origin))
		case l.destination.id:
			end.InwardIssue = new(l.source.linked(origin))
		default:
			continue
		}
		ends = append(ends, end)
	}
	return &ends
}

func (s *Service) getLink(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := linkID(r)
	if err != nil {
		return err
	}
	l, err := linkByID(r.Context(), s.DB, u, id)
	if err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	httpapi.JSON(w, http.StatusOK, api.IssueLink{Id: new(strconv.FormatInt(l.id, 10)), Self: new(linkSelf(origin, l.id)), Type: l.kind.API(origin),
		InwardIssue: l.source.linked(origin), OutwardIssue: l.destination.linked(origin)})
	return nil
}

func linkID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("linkId"), 10, 64)
	if err != nil {
		return 0, httpapi.Fail(http.StatusBadRequest, "The ID of a link is a number.")
	}
	return id, nil
}

// readIssueName reads {"id": "10001"} or {"key": "DEMO-1"}.
func readIssueName(value json.RawMessage) string {
	var ref struct {
		ID  json.RawMessage `json:"id"`
		Key string          `json:"key"`
	}
	if json.Unmarshal(value, &ref) != nil {
		return ""
	}
	return cmp.Or(strings.Trim(string(ref.ID), `"`), ref.Key)
}

func readLinkType(ctx context.Context, tx pgx.Tx, u auth.User, value json.RawMessage) (metadata.LinkType, error) {
	all, err := metadata.ReadLinkTypes(ctx, tx, u.AccountID)
	if err != nil {
		return metadata.LinkType{}, err
	}
	ref, ok := readReference(value)
	if ok {
		if t, found := metadata.FindLinkType(all, ref.id, ref.name); found {
			return t, nil
		}
	}
	return metadata.LinkType{}, errLinkType
}

func (s *Service) addLink(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[struct {
		Type         json.RawMessage            `json:"type"`
		InwardIssue  json.RawMessage            `json:"inwardIssue"`
		OutwardIssue json.RawMessage            `json:"outwardIssue"`
		Comment      map[string]json.RawMessage `json:"comment"`
	}](w, r)
	if err != nil {
		return err
	}
	if in.Type == nil || in.InwardIssue == nil || in.OutwardIssue == nil {
		return httpapi.Fail(http.StatusBadRequest, "Send type, inwardIssue and outwardIssue.")
	}
	var comment *NewComment
	if in.Comment != nil {
		c, errs := ReadComment(in.Comment)
		if err := invalid(errs); err != nil {
			return err
		}
		comment = &c
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		source, err := findNamed(ctx, tx, u, readIssueName(in.InwardIssue))
		if err != nil {
			return err
		}
		destination, err := findNamed(ctx, tx, u, readIssueName(in.OutwardIssue))
		if err != nil {
			return err
		}
		if source.id == destination.id {
			return errSameIssue
		}
		grants, err := lockToLink(ctx, tx, u, &source, &destination, comment)
		if err != nil {
			return err
		}
		kind, err := readLinkType(ctx, tx, u, in.Type)
		if err != nil {
			return err
		}
		added, err := saveLink(ctx, tx, u, kind, source, destination)
		if err != nil {
			return err
		}
		if added {
			if err := recordLink(ctx, tx, u, link{0, kind, source, destination}, true); err != nil {
				return err
			}
		}
		if comment == nil {
			return nil
		}
		return addLinkComment(ctx, tx, u, source, grants, *comment)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusCreated)
	return nil
}

func (s *Service) removeLink(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := linkID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		l, err := linkByID(ctx, tx, u, id)
		if err != nil {
			return err
		}
		if _, err := lockToLink(ctx, tx, u, &l.source, &l.destination, nil); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "DELETE FROM issue_links WHERE id = $1", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errLinkNotFound
		}
		return recordLink(ctx, tx, u, l, false)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// lockProjects locks the projects of linked issues, in one order for everyone.
// Whoever locks an issue has locked its project before, so after this the issues
// can be locked in any order.
func lockProjects(ctx context.Context, tx pgx.Tx, u auth.User, ids ...int64) error {
	_, err := tx.Exec(ctx, "SELECT FROM projects WHERE id = ANY($1) AND id IN (SELECT visible_projects($2)) ORDER BY id FOR UPDATE", ids, u.AccountID)
	return err
}

// lockLinked locks an issue at the other end of a link and reads it again. That
// issue changes too, so it must not be archived.
func lockLinked(ctx context.Context, tx pgx.Tx, u auth.User, id int64) (issue, error) {
	if _, err := tx.Exec(ctx, "SELECT FROM issues i WHERE i.id = $1 AND "+access.VisibleIssue("i", "$2")+" FOR UPDATE", id, u.AccountID); err != nil {
		return issue{}, err
	}
	i, err := findNamed(ctx, tx, u, strconv.FormatInt(id, 10))
	if err == nil && i.archived.at != nil {
		return issue{}, httpapi.Archived
	}
	return i, err
}

// lockToLink locks both issues for someone who may link one of them, and reads
// them again. With a comment, that has to be the source, which gets it.
func lockToLink(ctx context.Context, tx pgx.Tx, u auth.User, source, destination *issue, comment *NewComment) (access.Grants, error) {
	on, other := source, destination
	var groups []string
	if comment != nil {
		groups = comment.Visibility.Groups()
	} else if may, err := mayLink(ctx, tx, u, source.id); err != nil {
		return access.Grants{}, err
	} else if !may {
		on, other = destination, source
	}
	if err := lockProjects(ctx, tx, u, source.projectID, destination.projectID); err != nil {
		return access.Grants{}, err
	}
	grants, err := access.RequireOnIssue(ctx, tx, u.AccountID, on.projectID, on.id, access.LinkIssues, groups...)
	if errors.Is(err, access.Forbidden) {
		return grants, errMayNotLink
	}
	if err != nil {
		return grants, err
	}
	if *on, err = findNamed(ctx, tx, u, strconv.FormatInt(on.id, 10)); err != nil {
		return grants, err
	}
	*other, err = lockLinked(ctx, tx, u, other.id)
	return grants, err
}

// mayLink says which issue to ask for the permission. RequireOnIssue decides.
func mayLink(ctx context.Context, tx pgx.Tx, u auth.User, id int64) (may bool, err error) {
	if access.LinkIssues.Allows(u.Administrator, nil) {
		return true, nil
	}
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM issues i WHERE i.id = $1 AND `+access.VisibleIssue("i", "$2")+` AND (
			EXISTS (SELECT 1 FROM project_permissions g WHERE g.project_id = i.project_id AND g.account_id = $2 AND g.permission = $3)
			OR EXISTS (SELECT 1 FROM issue_permissions g WHERE g.issue_id = i.id AND g.account_id = $2 AND g.permission = $3)))`,
		id, u.AccountID, access.LinkIssues).Scan(&may)
	return may, err
}

// saveLink links two issues that lockToLink or lockNewLinks has locked, and
// returns false if they already were.
func saveLink(ctx context.Context, tx pgx.Tx, u auth.User, kind metadata.LinkType, source, destination issue) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM issue_links WHERE type_id = $1
			AND (source_id = $2 AND destination_id = $3 OR $4 AND source_id = $3 AND destination_id = $2))`,
		kind.ID, source.id, destination.id, kind.Symmetric()).Scan(&exists); err != nil || exists {
		return false, err
	}
	for _, i := range []issue{source, destination} {
		// Hidden links don't count, because the refusal would tell of them.
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM issue_links l
				JOIN issues i ON i.id = CASE l.source_id WHEN $1 THEN l.destination_id ELSE l.source_id END
				WHERE (l.source_id = $1 OR l.destination_id = $1) AND `+access.VisibleIssue("i", "$2"), i.id, u.AccountID).Scan(&count); err != nil {
			return false, err
		}
		if count >= maxLinks {
			return false, errTooMany
		}
	}
	_, err := tx.Exec(ctx, "INSERT INTO issue_links (type_id, source_id, destination_id) VALUES ($1, $2, $3)", kind.ID, source.id, destination.id)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "issue_links_type_id_fkey" {
		return false, errLinkType // deleted since we read it
	}
	return err == nil, err
}

// changes returns the entries in the history of the source and the destination.
func (l link) changes(added bool) (source, destination Change) {
	change := func(description string, other issue) Change {
		text := description + " " + other.key()
		if added {
			return Change{Field: "Link", To: other.key(), ToText: text, Linked: other.id}
		}
		return Change{Field: "Link", From: other.key(), FromText: text, Linked: other.id}
	}
	return change(l.kind.Outward, l.destination), change(l.kind.Inward, l.source)
}

// touch marks both issues as updated if everyone who sees one of them sees the
// other as well. For others, a new time would tell of a link that they can't see.
func (l link) touch(ctx context.Context, tx pgx.Tx, u auth.User) error {
	if l.source.projectID != l.destination.projectID || l.source.level != "" || l.destination.level != "" {
		return nil
	}
	return Touch(ctx, tx, u, []int64{l.source.id, l.destination.id})
}

func recordLink(ctx context.Context, tx pgx.Tx, u auth.User, l link, added bool) error {
	if err := l.touch(ctx, tx, u); err != nil {
		return err
	}
	atSource, atDestination := l.changes(added)
	if _, err := Record(ctx, tx, l.source.id, u, atSource); err != nil {
		return err
	}
	_, err := Record(ctx, tx, l.destination.id, u, atDestination)
	return err
}

func addLinkComment(ctx context.Context, tx pgx.Tx, u auth.User, i issue, grants access.Grants, c NewComment) error {
	if !grants.Can(access.AddComments) {
		return httpapi.Invalid(map[string]string{"comment": "You cannot comment on this issue."})
	}
	limits, err := c.Visibility.Limits(ctx, tx, u, i.projectID, "comment")
	if err != nil {
		return err
	}
	if err := CheckPictures(ctx, tx, u, i.id, "comment", c.Body, nil); err != nil {
		return err
	}
	id, err := AddComment(ctx, tx, u, i.id, c.Body, limits)
	if err != nil {
		return err
	}
	mentioned := Mentioned(c.Body, nil)
	if err := AutoWatch(ctx, tx, u, i.id, id, append(slices.Clone(mentioned), u.AccountID)...); err != nil {
		return err
	}
	if c.Visibility == nil || c.Visibility.Everyone() {
		if err := Touch(ctx, tx, u, []int64{i.id}); err != nil {
			return err
		}
	}
	return notifications.Send(ctx, tx, u.AccountID, i.id, notifications.Event{CommentID: id, InComment: mentioned})
}

// newLink is a link to add while its issue is created or edited.
type newLink struct {
	kind   json.RawMessage
	name   string // of the other issue
	source bool   // the created or edited issue is the source
	link   link   // set by lockNewLinks, with only the other issue
}

const badLinks = "Add links with a type and either an inwardIssue or an outwardIssue."

// takeLinks removes the links from in and returns them.
func (in *input) takeLinks() ([]newLink, error) {
	operations, ok := in.Update["issuelinks"]
	if !ok {
		return nil, nil
	}
	refused := httpapi.Invalid(map[string]string{"issuelinks": badLinks})
	if len(operations) > maxLinks {
		return nil, errTooMany
	}
	var out []newLink
	for _, operation := range operations {
		var value struct {
			Type         json.RawMessage `json:"type"`
			InwardIssue  json.RawMessage `json:"inwardIssue"`
			OutwardIssue json.RawMessage `json:"outwardIssue"`
		}
		if len(operation) != 1 || operation["add"] == nil || json.Unmarshal(operation["add"], &value) != nil ||
			value.Type == nil || (value.InwardIssue == nil) == (value.OutwardIssue == nil) {
			return nil, refused
		}
		// As in answers, the name of the other issue says where it stands.
		l := newLink{kind: value.Type, name: readIssueName(value.OutwardIssue), source: true}
		if value.OutwardIssue == nil {
			l.name, l.source = readIssueName(value.InwardIssue), false
		}
		out = append(out, l)
	}
	delete(in.Update, "issuelinks")
	return out, nil
}

// lockLinkProjects runs before anything else locks the project of the issue.
func lockLinkProjects(ctx context.Context, tx pgx.Tx, u auth.User, project int64, all []newLink) error {
	if len(all) == 0 {
		return nil
	}
	ids := []int64{project}
	for n := range all {
		other, err := findNamed(ctx, tx, u, all[n].name)
		if errors.Is(err, errNotFound) {
			return httpapi.Invalid(map[string]string{"issuelinks": errNotFound.Message})
		}
		if err != nil {
			return err
		}
		all[n].link.id = other.id
		ids = append(ids, other.projectID)
	}
	return lockProjects(ctx, tx, u, ids...)
}

// lockNewLinks locks the other issues once the permissions are known.
func lockNewLinks(ctx context.Context, tx pgx.Tx, u auth.User, grants access.Grants, all []newLink) error {
	if len(all) > 0 && !grants.Can(access.LinkIssues) {
		return httpapi.Invalid(map[string]string{"issuelinks": "You cannot link this issue."})
	}
	for n := range all {
		other, err := lockLinked(ctx, tx, u, all[n].link.id)
		if err != nil {
			return err
		}
		kind, err := readLinkType(ctx, tx, u, all[n].kind)
		if errors.Is(err, errLinkType) {
			return httpapi.Invalid(map[string]string{"issuelinks": errLinkType.Message})
		}
		if err != nil {
			return err
		}
		all[n].link = link{kind: kind, source: other, destination: other}
	}
	return nil
}

// saveLinks adds the links to i, which is saved already, and records them in the
// history of the other issues. It returns the entries for that of i.
func (i issue) saveLinks(ctx context.Context, tx pgx.Tx, u auth.User, all []newLink) (own []Change, err error) {
	for _, l := range all {
		if l.source {
			l.link.source = i
		} else {
			l.link.destination = i
		}
		if l.link.source.id == l.link.destination.id {
			return nil, httpapi.Invalid(map[string]string{"issuelinks": errSameIssue.Message})
		}
		added, err := saveLink(ctx, tx, u, l.link.kind, l.link.source, l.link.destination)
		if err != nil {
			return nil, err
		}
		if !added {
			continue
		}
		if err := l.link.touch(ctx, tx, u); err != nil {
			return nil, err
		}
		mine, theirs := l.link.changes(true)
		other := l.link.destination
		if !l.source {
			mine, theirs, other = theirs, mine, l.link.source
		}
		if _, err := Record(ctx, tx, other.id, u, theirs); err != nil {
			return nil, err
		}
		own = append(own, mine)
	}
	return own, nil
}
