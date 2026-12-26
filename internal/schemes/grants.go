package schemes

import (
	"context"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// row is a grant as it is stored. At most one of the holder's IDs is set.
type row struct {
	permission access.Permission
	kind       string
	role       int64
	group      string
	account    string
}

func refuse(message string) error {
	return httpapi.Invalid(map[string]string{"permissions": message})
}

// insert returns pgx.ErrNoRows if the scheme has the grant already.
func (g row) insert(ctx context.Context, tx pgx.Tx, scheme int64) (id int64, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO permission_grants (scheme_id, permission, holder, role_id, group_id, account_id)
		VALUES ($1, $2, $3, nullif($4::bigint, 0), nullif($5::text, '')::uuid, nullif($6::text, ''))
		ON CONFLICT ON CONSTRAINT permission_grants_once DO NOTHING RETURNING id`,
		scheme, g.permission, g.kind, g.role, g.group, g.account).Scan(&id)
	return id, err
}

// resolve checks grants, finds their holders and locks the groups and then the
// roles, in the order of their IDs like access.LockRoles.
func resolve(ctx context.Context, tx pgx.Tx, in []api.PermissionGrant) ([]row, error) {
	out := make([]row, len(in))
	groupIDs, groupNames, roles, accounts := []string{}, []string{}, []int64{access.LeadRole}, []string{}
	for i, g := range in {
		if g.Permission == nil || !access.Permission(*g.Permission).Assignable() {
			return nil, refuse("Choose a known project permission that can be granted.")
		}
		if g.Holder == nil {
			return nil, refuse("Say who holds the permission.")
		}
		out[i] = row{permission: access.Permission(*g.Permission), kind: g.Holder.Type}
		parameter, value := text(g.Holder.Parameter), text(g.Holder.Value)
		one := value
		if one == "" {
			one = parameter
		}
		switch g.Holder.Type {
		case "projectLead", "reporter", "assignee":
			if one != "" {
				return nil, refuse("This kind of holder has no parameter or value.")
			}
			if g.Holder.Type != "projectLead" && !out[i].permission.OnIssue() {
				return nil, refuse("The reporter and the assignee can only get permissions for existing issues.")
			}
			continue
		case "projectRole", "user":
			if parameter != "" && parameter != one {
				return nil, refuse("The parameter and the value name different holders.")
			}
		case "group":
		default:
			return nil, refuse("The holder must be a projectRole, group, user, projectLead, reporter or assignee.")
		}
		if one == "" {
			return nil, refuse("Say which role, group or person holds the permission.")
		}
		switch g.Holder.Type {
		case "projectRole":
			id, err := strconv.ParseInt(one, 10, 64)
			if err != nil || id < 1 {
				return nil, refuse("Choose an existing role.")
			}
			out[i].role = id
			roles = append(roles, id)
		case "user":
			out[i].account = one
			accounts = append(accounts, one)
		case "group":
			if value != "" {
				groupIDs = append(groupIDs, value)
			} else {
				groupNames = append(groupNames, parameter)
			}
		}
	}

	byName, byID := map[string]string{}, map[string]bool{}
	rows, err := tx.Query(ctx, `SELECT id::text, name FROM groups WHERE id::text = ANY($1) OR name = ANY($2)
		ORDER BY id FOR SHARE`, groupIDs, groupNames)
	if err != nil {
		return nil, err
	}
	var id, name string
	if _, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		byName[name], byID[id] = id, true
		return nil
	}); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, "SELECT id FROM roles WHERE id = ANY($1) ORDER BY id FOR SHARE", roles)
	if err != nil {
		return nil, err
	}
	foundRoles, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	// Deactivated people keep their grants, so a scheme can be saved with them.
	rows, err = tx.Query(ctx, "SELECT account_id FROM users WHERE account_id = ANY($1)", accounts)
	if err != nil {
		return nil, err
	}
	foundAccounts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for i := range out {
		switch g := &out[i]; g.kind {
		case "projectRole":
			if !slices.Contains(foundRoles, g.role) {
				return nil, refuse("Choose an existing role.")
			}
		case "group":
			if g.group = text(in[i].Holder.Value); g.group == "" {
				g.group = byName[text(in[i].Holder.Parameter)]
			}
			if !byID[g.group] {
				return nil, refuse("Choose an existing group.")
			}
		case "user":
			if !slices.Contains(foundAccounts, g.account) {
				return nil, refuse("Choose a person who has an account.")
			}
		}
	}
	return out, nil
}

// replace gives the scheme exactly these grants, and the role of the lead all
// permissions. Grants that stay keep their IDs. The scheme must be locked.
func replace(ctx context.Context, tx pgx.Tx, scheme int64, in []api.PermissionGrant) error {
	want, err := resolve(ctx, tx, in)
	if err != nil {
		return err
	}
	seen := map[row]bool{}
	for _, g := range want {
		if seen[g] {
			return refuse("Send each grant only once.")
		}
		seen[g] = true
	}
	keys := access.All()
	slices.Sort(keys)
	for _, p := range keys {
		if g := (row{permission: p, kind: "projectRole", role: access.LeadRole}); p.Assignable() && !seen[g] {
			seen[g] = true
			want = append(want, g)
		}
	}
	rows, err := tx.Query(ctx, `SELECT id, permission, holder, coalesce(role_id, 0), coalesce(group_id::text, ''), coalesce(account_id, '')
		FROM permission_grants WHERE scheme_id = $1`, scheme)
	if err != nil {
		return err
	}
	gone := []int64{}
	var id int64
	var g row
	if _, err := pgx.ForEachRow(rows, []any{&id, &g.permission, &g.kind, &g.role, &g.group, &g.account}, func() error {
		if !seen[g] {
			gone = append(gone, id)
		}
		delete(seen, g)
		return nil
	}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM permission_grants WHERE id = ANY($1)", gone); err != nil {
		return err
	}
	for _, g := range want {
		if !seen[g] {
			continue
		}
		if _, err := g.insert(ctx, tx, scheme); err != nil {
			return err
		}
	}
	return nil
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
