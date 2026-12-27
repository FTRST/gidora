package dashboards

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/filters"
	"github.com/occupysaas/gidora/internal/httpapi"
)

func (s service) bulk(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.BulkEditShareableEntityRequest](w, r)
	if err != nil {
		return err
	}
	ids := in.EntityIds
	slices.Sort(ids)
	if len(ids) == 0 || len(ids) > 100 || len(slices.Compact(ids)) != len(ids) {
		return invalid("entityIds", "Choose 1 to 100 different dashboards.")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		admin := in.Action == "changeOwner" && access.Administer.Allows(u.Administrator, nil)
		const targets = " FROM dashboards d WHERE d.id = ANY($2) AND (" + visible + " OR ($3 AND " + shared + "))"
		tag, err := tx.Exec(ctx, "SELECT d.id"+targets+" ORDER BY d.id FOR UPDATE", u.AccountID, ids, admin)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(ids)) {
			return missing
		}
		var count int
		var allowed bool
		err = tx.QueryRow(ctx, "SELECT count(*), coalesce(bool_and(d.owner = $1 OR $3), false)"+targets, u.AccountID, ids, admin).Scan(&count, &allowed)
		if err != nil {
			return err
		}
		if count != len(ids) {
			return missing
		}
		if !allowed {
			return forbidden
		}
		if in.ExtendAdminPermissions != nil && *in.ExtendAdminPermissions {
			return invalid("extendAdminPermissions", "Only owners can edit dashboards.")
		}
		switch in.Action {
		case "changeOwner":
			next := in.ChangeOwnerDetails
			if next == nil || next.AutofixName || next.NewOwner == "" || in.PermissionDetails != nil {
				return invalid("changeOwnerDetails", "Choose a new owner without automatic renaming.")
			}
			if err := recipient(ctx, tx, u, next.NewOwner, ids); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "UPDATE dashboards SET owner = $1 WHERE id = ANY($2)", next.NewOwner, ids)
			return checkName(err)
		case "changePermission", "addPermission", "removePermission":
			p := in.PermissionDetails
			if p == nil || p.SharePermissions == nil || len(p.EditPermissions) > 0 || in.ChangeOwnerDetails != nil {
				return invalid("permissionDetails", "Supply only view permissions.")
			}
			var shares []filters.Share
			var kept []int64
			if in.Action == "changePermission" {
				shares, kept, err = replacement(ctx, tx, u, ids, p.SharePermissions)
			} else {
				shares, err = filters.DashboardShares(ctx, tx, u, p.SharePermissions)
			}
			if err != nil {
				return err
			}
			return changeShares(ctx, tx, ids, in.Action, shares, kept...)
		default:
			return invalid("action", "Unknown dashboard action.")
		}
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 200, api.BulkEditShareableEntityResponse{Action: api.BulkEditShareableEntityResponseAction(in.Action)})
	return nil
}

// replacement checks the entries that replace all others. Someone who sends back what they
// read may have lost sight of a project since. They can't name it, so its entry
// comes with its ID and stays: those are the IDs that this returns.
func replacement(ctx context.Context, tx pgx.Tx, u auth.User, ids []int64, list []api.SharePermission) ([]filters.Share, []int64, error) {
	unknown, known := []int64{}, []api.SharePermission{}
	for _, p := range list {
		if p.Type == api.SharePermissionTypeProjectUnknown && p.Id != nil {
			unknown = append(unknown, *p.Id)
		} else {
			known = append(known, p)
		}
	}
	shares, err := filters.DashboardShares(ctx, tx, u, known)
	if err != nil || len(unknown) == 0 {
		return shares, nil, err
	}
	rows, err := tx.Query(ctx, `SELECT s.id FROM dashboard_shares s WHERE s.dashboard_id = ANY($1) AND s.id = ANY($2)`, ids, unknown)
	if err != nil {
		return nil, nil, err
	}
	kept, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	return shares, kept, err
}

func changeShares(ctx context.Context, tx pgx.Tx, ids []int64, action api.BulkEditShareableEntityRequestAction, shares []filters.Share, kept ...int64) error {
	if action == "changePermission" || action == "addPermission" && slices.Contains(shares, filters.Share{}) {
		if _, err := tx.Exec(ctx, "DELETE FROM dashboard_shares WHERE dashboard_id = ANY($1) AND id <> ALL(coalesce($2, '{}'::bigint[]))", ids, kept); err != nil {
			return err
		}
	}
	for _, p := range shares {
		query := `INSERT INTO dashboard_shares(dashboard_id, project_id, role_id, group_id)
		SELECT unnest($1::bigint[]), nullif($2::bigint, 0), nullif($3::bigint, 0), nullif($4::text, '')::uuid ON CONFLICT DO NOTHING`
		if action == "removePermission" {
			query = `DELETE FROM dashboard_shares WHERE dashboard_id = ANY($1) AND coalesce(project_id, 0) = $2
		AND coalesce(role_id, 0) = $3 AND coalesce(group_id::text, '') = $4`
		}
		if _, err := tx.Exec(ctx, query, ids, p.Project, p.Role, p.Group); err != nil {
			return err
		}
	}
	if action == "removePermission" {
		return nil
	}
	var invalidList bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM dashboard_shares WHERE dashboard_id = ANY($1)
		GROUP BY dashboard_id HAVING count(*) > 50 OR (count(*) > 1 AND bool_or(project_id IS NULL AND group_id IS NULL)))`, ids).Scan(&invalidList)
	if err == nil && invalidList {
		return invalid("sharePermissions", "Choose up to 50 grants or everyone signed in.")
	}
	return err
}
