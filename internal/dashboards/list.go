package dashboards

import (
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/filters"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const (
	visible   = "d.id IN (SELECT visible_dashboards($1))"
	shared    = "EXISTS (SELECT 1 FROM dashboard_shares s WHERE s.dashboard_id = d.id)"
	favourite = "EXISTS (SELECT 1 FROM dashboard_favourites f WHERE f.dashboard_id = d.id AND f.account_id = $1)"
	from      = " FROM dashboards d JOIN users u ON u.account_id = d.owner WHERE "
)

func (s service) read(r *http.Request, tx pgx.Tx, u auth.User, where string, args ...any) ([]api.Dashboard, error) {
	ctx, origin := r.Context(), s.Origin(r)
	rows, err := tx.Query(ctx, `SELECT d.id, d.name, d.description, d.owner, u.display_name, u.active, `+visible+","+favourite+from+where, append([]any{u.AccountID}, args...)...)
	if err != nil {
		return nil, err
	}
	ids, all := []int64{}, []int64{}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Dashboard, error) {
		var d api.Dashboard
		var id int64
		var owner api.UserBean
		var seen, star bool
		if err := row.Scan(&id, &d.Name, &d.Description, &owner.AccountId, &owner.DisplayName, &owner.Active, &seen, &star); err != nil {
			return d, err
		}
		own := *owner.AccountId == u.AccountID
		ids = append(ids, id)
		if own || !seen {
			all = append(all, id)
		}
		if !seen {
			d.Description = nil
		}
		owner.Self = new(origin + "/rest/api/3/user?accountId=" + url.QueryEscape(*owner.AccountId))
		d.Id = new(strconv.FormatInt(id, 10))
		d.Self = new(origin + base + "/" + *d.Id)
		d.Owner = &owner
		d.IsWritable = &own
		d.IsFavourite = new(seen && star)
		d.Popularity = new(int64(0))
		if *d.IsFavourite {
			*d.Popularity = 1
		}
		d.EditPermissions = &[]api.SharePermission{}
		d.SystemDashboard = new(false)
		return d, nil
	})
	if err != nil {
		return nil, err
	}
	shares, err := filters.ReadDashboardShares(ctx, tx, origin, u, ids, all)
	if err != nil {
		return nil, err
	}
	for i, id := range ids {
		list := append([]api.SharePermission{}, shares[id]...)
		out[i].SharePermissions = &list
	}
	return out, nil
}

func (s service) readOne(r *http.Request, tx pgx.Tx, u auth.User, id int64) (api.Dashboard, error) {
	list, err := s.read(r, tx, u, visible+" AND d.id = $2", id)
	if err != nil {
		return api.Dashboard{}, err
	}
	if len(list) == 0 {
		return api.Dashboard{}, missing
	}
	return list[0], nil
}

func (s service) one(w http.ResponseWriter, r *http.Request, u auth.User) error {
	var out api.Dashboard
	err := s.with(r, u, false, func(tx pgx.Tx, id int64) error {
		var err error
		out, err = s.readOne(r, tx, u, id)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, out)
	return nil
}

func (s service) list(w http.ResponseWriter, r *http.Request, u auth.User) error {
	search := r.URL.Path == base+"/search"
	q := r.URL.Query()
	size := 20
	if search {
		size = 50
	}
	start, limit, err := httpapi.Page(q, size, 100)
	if err != nil {
		return err
	}
	if !search && start > math.MaxInt32 {
		return invalid("startAt", "Page outside range.")
	}
	override, err := httpapi.Bool(q, "overrideSharePermissions")
	if err != nil {
		return err
	}
	where := visible
	order := "lower(d.name)"
	args := []any{}
	if !search {
		switch q.Get("filter") {
		case "":
		case "my":
			where += " AND d.owner = $1"
		case "favourite":
			where += " AND " + favourite
		default:
			return invalid("filter", "Use my or favourite.")
		}
	} else {
		override = override && access.Administer.Allows(u.Administrator, nil)
		if override {
			where = "(" + visible + " OR " + shared + ")"
		}
		sort := strings.TrimLeft(q.Get("orderBy"), "+ ")
		switch strings.TrimPrefix(sort, "-") {
		case "", "name":
		case "description":
			if override {
				return invalid("orderBy", "Descriptions are private.")
			}
			order = "lower(d.description)"
		case "id":
			order = "d.id"
		case "owner":
			order = "d.owner"
		case "favorite_count", "is_favorite":
			order = "(" + visible + " AND " + favourite + ")"
		default:
			return invalid("orderBy", "Unknown order.")
		}
		if strings.HasPrefix(sort, "-") {
			order += " DESC"
		}
		switch q.Get("status") {
		case "", "active":
		case "deleted", "archived":
			where += " AND false"
		default:
			return invalid("status", "Unknown status.")
		}
		project := number(q.Get("projectId"))
		if project == 0 && q.Has("projectId") {
			return invalid("projectId", "Invalid project.")
		}
		where += ` AND strpos(lower(d.name), lower($2)) > 0 AND ($3 = '' OR d.owner = $3)
		AND ($4 = '' OR lower(u.display_name) = lower($4))
		AND ($5 = '' OR EXISTS(SELECT 1 FROM dashboard_shares s WHERE s.dashboard_id = d.id AND s.group_id::text = $5))
		AND ($6 = '' OR EXISTS(SELECT 1 FROM dashboard_shares s JOIN groups g ON g.id = s.group_id WHERE s.dashboard_id = d.id AND g.name = $6))
		AND ($7::bigint = 0 OR $7 IN (SELECT visible_projects($1)) AND EXISTS(
		SELECT 1 FROM dashboard_shares s WHERE s.dashboard_id = d.id AND s.project_id = $7))`
		args = []any{q.Get("dashboardName"), q.Get("accountId"), q.Get("owner"), q.Get("groupId"), q.Get("groupname"), project}
	}
	var total int64
	var values []api.Dashboard
	ctx := r.Context()
	err = pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*)"+from+where, append([]any{u.AccountID}, args...)...).Scan(&total); err != nil {
			return err
		}
		page := " LIMIT $2 OFFSET $3"
		if search {
			page = " LIMIT $8 OFFSET $9"
		}
		var err error
		values, err = s.read(r, tx, u, where+" ORDER BY "+order+",d.id"+page, append(args, limit, start)...)
		return err
	})
	if err != nil {
		return err
	}
	self, next, last := httpapi.PageLinks(r, s.Origin(r), start, limit, len(values), total)
	if search {
		httpapi.JSON(w, 200, api.PageBeanDashboard{Self: self, NextPage: next, IsLast: last, StartAt: &start, MaxResults: &limit, Total: &total, Values: &values})
	} else {
		var prev *string
		if start > 0 && limit > 0 {
			q.Set("startAt", strconv.FormatInt(max(0, start-int64(limit)), 10))
			prev = new(s.Origin(r) + base + "?" + q.Encode())
		}
		httpapi.JSON(w, 200, api.PageOfDashboards{StartAt: new(int32(start)), MaxResults: &limit, Total: new(int32(total)), Dashboards: &values, Next: next, Prev: prev})
	}
	return nil
}
