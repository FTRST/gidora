package metadata

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
)

// Category says how far along the issues with a status are. These are the keys
// that clients know, and the database has the same ones.
type Category string

const (
	ToDo       Category = "new"
	InProgress Category = "indeterminate"
	Finished   Category = "done"
)

// Categories are in the order that work goes through them.
var Categories = []Category{ToDo, InProgress, Finished}

// Clients know the categories by their published IDs too.
var published = map[Category]struct {
	id          int64
	color, name string
}{
	ToDo:       {2, "blue-gray", "To Do"},
	InProgress: {4, "yellow", "In Progress"},
	Finished:   {3, "green", "Done"},
}

// Status is one of the statuses that every project shares.
type Status struct {
	Entry
	Category Category
}

// Querier is a database pool or a transaction.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// ReadStatuses returns every status, in the order people see them.
func ReadStatuses(ctx context.Context, db Querier) ([]Status, error) {
	rows, err := db.Query(ctx, "SELECT id, name, description, category::text FROM statuses ORDER BY position, id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (s Status, err error) {
		err = row.Scan(&s.ID, &s.Name, &s.Description, &s.Category)
		return s, err
	})
}

// FindStatus returns the status with this ID, or else the one with this name.
func FindStatus(all []Status, idOrName string) (Status, bool) {
	for _, s := range all {
		if strconv.Itoa(s.ID) == idOrName {
			return s, true
		}
	}
	for _, s := range all {
		if strings.EqualFold(s.Name, idOrName) {
			return s, true
		}
	}
	return Status{}, false
}

// FindCategory returns the category with this ID, key or name.
func FindCategory(text string) (Category, bool) {
	for _, c := range Categories {
		p := published[c]
		if strconv.FormatInt(p.id, 10) == text || strings.EqualFold(string(c), text) || strings.EqualFold(p.name, text) {
			return c, true
		}
	}
	return "", false
}

// API returns the category in the API's format.
func (c Category) API(origin string) api.StatusCategory {
	p := published[c]
	return api.StatusCategory{
		Self: ptr(fmt.Sprintf("%s/rest/api/3/statuscategory/%d", origin, p.id)),
		Id:   &p.id, Key: ptr(string(c)), ColorName: &p.color, Name: &p.name,
	}
}

// API returns the status in the API's format.
func (s Status) API(origin string) api.StatusDetails {
	return api.StatusDetails{
		Self: ptr(fmt.Sprintf("%s/rest/api/3/status/%d", origin, s.ID)), Id: ptr(strconv.Itoa(s.ID)),
		Name: &s.Name, Description: &s.Description, StatusCategory: ptr(s.Category.API(origin)),
	}
}

// StatusesAPI returns every status in the API's format.
func StatusesAPI(ctx context.Context, db Querier, origin string) ([]api.StatusDetails, error) {
	all, err := ReadStatuses(ctx, db)
	out := make([]api.StatusDetails, len(all))
	for i, s := range all {
		out[i] = s.API(origin)
	}
	return out, err
}

// ProjectStatuses follows the project's column order.
func ProjectStatuses(ctx context.Context, db Querier, viewer string, project int64) ([]Status, error) {
	rows, err := db.Query(ctx, `SELECT s.id,s.name,s.description,s.category::text
 FROM projects p JOIN scheme_workflows sw ON sw.scheme_id=p.workflow_scheme_id
 JOIN workflow_statuses ws ON ws.workflow_id=sw.workflow_id
 JOIN statuses s ON s.id=ws.status_id
 WHERE p.id=$1 AND p.id IN (SELECT visible_projects($2))
 GROUP BY s.id ORDER BY min(ws.position),s.id`, project, viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (s Status, err error) {
		err = row.Scan(&s.ID, &s.Name, &s.Description, &s.Category)
		return s, err
	})
}

// TypeStatuses reads the workflows of all requested types in one snapshot.
func TypeStatuses(ctx context.Context, db Querier, viewer string, project int64, kinds []int) (map[int][]Status, error) {
	rows, err := db.Query(ctx, `SELECT k.id,s.id,s.name,s.description,s.category::text
 FROM projects p CROSS JOIN unnest($3::integer[]) AS k(id)
 JOIN workflow_statuses ws ON ws.workflow_id=issue_workflow(p,k.id) JOIN statuses s ON s.id=ws.status_id
 WHERE p.id=$1 AND p.id IN (SELECT visible_projects($2))
 ORDER BY k.id,ws.position,s.id`, project, viewer, kinds)
	if err != nil {
		return nil, err
	}
	all := map[int][]Status{}
	var k int
	var s Status
	_, err = pgx.ForEachRow(rows, []any{&k, &s.ID, &s.Name, &s.Description, &s.Category}, func() error {
		all[k] = append(all[k], s)
		return nil
	})
	return all, err
}
