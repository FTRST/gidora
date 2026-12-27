package filters

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const isShared = "EXISTS (SELECT 1 FROM filter_shares s WHERE s.filter_id = f.id)"

// list answers with the caller's own filters or their favourites.
func (s service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	where := visible + " AND " + favourite
	if r.Pattern == "GET "+base+"/my" {
		also, err := httpapi.Bool(r.URL.Query(), "includeFavourites")
		if err != nil {
			return err
		}
		if also {
			where = "(f.owner = $1 OR " + where + ")"
		} else {
			where = "f.owner = $1"
		}
	}
	var all []api.Filter
	err := s.view(r.Context(), func(tx pgx.Tx) (err error) {
		all, err = s.read(r.Context(), tx, s.Origin(r), u, where+" ORDER BY lower(f.name), f.id")
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, all)
	return nil
}

func (s service) search(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	start, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	sub, err := httpapi.Bool(q, "isSubstringMatch")
	if err != nil {
		return err
	}
	override, err := httpapi.Bool(q, "overrideSharePermissions")
	if err != nil {
		return err
	}
	var ids []int64
	for _, item := range q["id"] {
		for _, part := range strings.Split(item, ",") {
			id, err := strconv.ParseInt(part, 10, 64)
			if err != nil {
				return httpapi.Fail(400, "Invalid filter ID.")
			}
			ids = append(ids, id)
		}
	}
	var project *int64
	if q.Get("projectId") != "" {
		id, err := strconv.ParseInt(q.Get("projectId"), 10, 64)
		if err != nil {
			return httpapi.Fail(400, "Invalid project ID.")
		}
		project = &id
	}
	order := "lower(f.name)"
	// An unescaped + in an address arrives as a space.
	sort := strings.TrimLeft(q.Get("orderBy"), "+ ")
	switch strings.TrimPrefix(sort, "-") {
	case "", "name":
	case "description":
		order = "lower(f.description)"
	case "id":
		order = "f.id"
	case "is_favourite", "favourite_count":
		order = favourite
	case "owner":
		order = "f.owner"
	case "is_shared":
		order = isShared
	default:
		return httpapi.Fail(400, "Unknown filter order.")
	}
	if strings.HasPrefix(sort, "-") {
		order += " DESC"
	}
	where := visible
	if override && access.Administer.Allows(u.Administrator, nil) {
		where = "(" + visible + " OR " + isShared + ")"
		if strings.Contains(order, "description") {
			return httpapi.Fail(400, "Unknown filter order.") // it would tell what the answer leaves out
		}
	}
	// A project that the caller can't see matches nothing, even if a filter has it.
	where += ` AND ($2 = '' OR lower(f.name) = lower($2) OR ($3 AND strpos(lower(f.name), lower($2)) > 0))
		AND ($4::bigint[] IS NULL OR f.id = ANY($4)) AND ($5 = '' OR f.owner = $5)
		AND ($6 = '' OR lower(u.display_name) = lower($6))
		AND ($7 = '' OR EXISTS (SELECT 1 FROM filter_shares s WHERE s.filter_id = f.id AND s.group_id::text = $7))
		AND ($8 = '' OR EXISTS (SELECT 1 FROM filter_shares s JOIN groups g ON g.id = s.group_id WHERE s.filter_id = f.id AND g.name = $8))
		AND ($9::bigint IS NULL OR $9 IN (SELECT visible_projects($1))
			AND EXISTS (SELECT 1 FROM filter_shares s WHERE s.filter_id = f.id AND s.project_id = $9))`
	args := []any{q.Get("filterName"), sub, ids, q.Get("accountId"), q.Get("owner"), q.Get("groupId"), q.Get("groupname"), project}
	origin := s.Origin(r)
	var total int64
	var found []api.Filter
	err = s.view(r.Context(), func(tx pgx.Tx) (err error) {
		if err := tx.QueryRow(r.Context(), "SELECT count(*)"+from+where, append([]any{u.AccountID}, args...)...).Scan(&total); err != nil {
			return err
		}
		found, err = s.read(r.Context(), tx, origin, u, where+" ORDER BY "+order+", f.id LIMIT $10 OFFSET $11", append(args, size, start)...)
		return err
	})
	if err != nil {
		return err
	}
	values := []api.FilterDetails{}
	for _, f := range found {
		values = append(values, api.FilterDetails{
			Id: f.Id, Name: f.Name, Description: f.Description, Jql: f.Jql, Owner: f.Owner, SharePermissions: f.SharePermissions,
			Self: f.Self, ViewUrl: f.ViewUrl, Favourite: f.Favourite, FavouritedCount: f.FavouritedCount,
		})
	}
	self, next, last := httpapi.PageLinks(r, origin, start, size, len(values), total)
	httpapi.JSON(w, 200, api.PageBeanFilterDetails{Self: self, NextPage: next, IsLast: last, Total: &total, StartAt: &start, MaxResults: &size, Values: &values})
	return nil
}
