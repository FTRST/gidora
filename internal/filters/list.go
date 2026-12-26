package filters

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	origin := s.Origin(r)
	search := r.Pattern == "GET "+base+"/search"
	order := "lower(name)"
	where := "owner=$1"
	args := []any{u.AccountID}
	var start int64
	var size int32
	if search {
		var err error
		start, size, err = httpapi.Page(q, 50, 100)
		if err != nil {
			return err
		}
		sub, err := httpapi.Bool(q, "isSubstringMatch")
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
		sort := q.Get("orderBy")
		if sort == "" {
			sort = "name"
		}
		field := sort
		if field[0] == '+' || field[0] == '-' {
			field = field[1:]
		}
		switch field {
		case "name":
		case "description":
			order = "lower(description)"
		case "id":
			order = "filters.id"
		case "is_favourite", "favourite_count":
			order = "favourite"
		case "owner", "is_shared":
			order = "owner"
		default:
			return httpapi.Fail(400, "Unknown filter order.")
		}
		if strings.HasPrefix(sort, "-") {
			order += " DESC"
		}
		where += ` AND ($2='' OR lower(name)=lower($2) OR ($3 AND strpos(lower(name),lower($2))>0))
			AND ($4::bigint[] IS NULL OR id=ANY($4)) AND ($5='' OR owner=$5)
			AND ($6='' OR lower($6)=lower($7)) AND NOT $8`
		shared := q.Has("groupId") || q.Has("groupname") || q.Has("projectId")
		args = append(args, q.Get("filterName"), sub, ids, q.Get("accountId"), q.Get("owner"), u.DisplayName, shared)
	} else if r.Pattern == "GET "+base+"/favourite" {
		where += " AND favourite"
	}
	rows, err := s.DB.Query(r.Context(), "SELECT "+columns+" FROM filters WHERE "+where+" ORDER BY "+order+", filters.id", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	all := []api.Filter{}
	for rows.Next() {
		f, err := scan(rows, origin, u)
		if err != nil {
			return err
		}
		all = append(all, f)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !search {
		httpapi.JSON(w, 200, all)
		return nil
	}
	values := []api.FilterDetails{}
	for _, f := range httpapi.Slice(all, start, size) {
		values = append(values, api.FilterDetails{
			Id: f.Id, Name: f.Name, Description: f.Description, Jql: f.Jql, Owner: f.Owner,
			Self: f.Self, ViewUrl: f.ViewUrl, Favourite: f.Favourite, FavouritedCount: f.FavouritedCount,
		})
	}
	total := int64(len(all))
	self, next, last := httpapi.PageLinks(r, origin, start, size, len(values), total)
	httpapi.JSON(w, 200, api.PageBeanFilterDetails{Self: self, NextPage: next, IsLast: last, Total: &total, StartAt: &start, MaxResults: &size, Values: &values})
	return nil
}
