package auth

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const (
	// How long someone keeps what the provider has taken away, at most.
	groupSessionLife = 12 * time.Hour

	maxClaimedGroups     = 1000
	maxProviderGroupName = 255
	maxGroupMappings     = 500
	maxAdminGroups       = 100

	// The deciding provider's groups come from SCIM and not from ID tokens.
	sourceSCIM = "scim"
)

func validProviderGroup(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= maxProviderGroupName && !strings.ContainsRune(name, 0)
}

// findClaim finds a claim by its name, or one inside another by a path such as
// realm_access.roles. Names can have dots too, so the longest name that is there
// wins at each level. It returns nil if there is none.
func findClaim(claims map[string]any, name string) any {
	for end := len(name); end > 0; end = strings.LastIndexByte(name[:end], '.') {
		claim := claims[name[:end]]
		if claim == nil {
			continue
		}
		if end == len(name) {
			return claim
		}
		inside, _ := claim.(map[string]any)
		return findClaim(inside, name[end+1:])
	}
	return nil
}

// readGroups takes someone's groups from what the provider says about them.
func (i *identity) readGroups(claims map[string]any, name string) {
	claim := findClaim(claims, name)
	i.groups, i.groupsProblem = groupNames(claim), ""
	if claim == nil {
		i.groupsProblem = api.ProviderSettingsGroupsProblemMissing
	} else if i.groups == nil {
		i.groupsProblem = api.ProviderSettingsGroupsProblemUnusable
	}
}

// groupNames reads the claim with someone's groups. It returns nil if the claim
// can't be used, which is not the same as being in no group. Names that no
// mapping can have are left out.
func groupNames(claim any) []string {
	var all []any
	switch claim := claim.(type) {
	case string:
		all = []any{claim}
	case []any:
		all = claim
	default:
		return nil
	}
	if len(all) > maxClaimedGroups {
		return nil
	}
	names := []string{}
	for _, v := range all {
		name, ok := v.(string)
		if !ok {
			return nil
		}
		if validProviderGroup(name) {
			names = append(names, name)
		}
	}
	return names
}

// lockAdministration makes changes to accounts wait for each other. Take it
// before any other lock.
func lockAdministration(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('account administration'))")
	return err
}

// begin runs change in a transaction, and again if PostgreSQL ended it to
// resolve a deadlock. Changing several groups at once can cause one, because a
// change in a project locks the groups of two people one after the other.
func (s *Service) begin(ctx context.Context, change func(pgx.Tx) error) error {
	for try := 1; ; try++ {
		err := pgx.BeginFunc(ctx, s.DB, change)
		var pg *pgconn.PgError
		if try == 3 || !errors.As(err, &pg) || pg.Code != "40P01" {
			return err
		}
	}
}

// followGroups gives the person who is signing in through p the groups and the
// administrator rights that p says, if p is the one that decides about them. It
// returns how long the session may last. The caller holds lockAdministration and
// the person's row.
func (o *openID) followGroups(ctx context.Context, tx pgx.Tx, id string, p *provider, person *identity) (time.Duration, error) {
	var mapped bool
	var admins []string
	var decides, source string
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM provider_groups), administrator_groups, groups_provider, groups_source FROM sign_in_settings").Scan(&mapped, &admins, &decides, &source)
	if err != nil {
		return 0, err
	}
	if !mapped && len(admins) == 0 {
		return sessionLife, nil
	}
	if p.ID != decides || source == sourceSCIM {
		return groupSessionLife, nil
	}
	if person.groups == nil {
		slog.Warn("OpenID groups were not updated", "provider", p.ID, "reason", person.groupsProblem, "claim", p.GroupsClaim)
		_, err := tx.Exec(ctx, `INSERT INTO group_problems (provider, problem, at) VALUES ($1, $2, now())
			ON CONFLICT (provider) DO UPDATE SET problem = excluded.problem, at = excluded.at`, p.ID, person.groupsProblem)
		return groupSessionLife, err
	}
	if len(admins) > 0 {
		admin := slices.ContainsFunc(admins, func(name string) bool { return slices.Contains(person.groups, name) })
		if err := o.setAdministrator(ctx, tx, id, admin); err != nil {
			return 0, err
		}
	}

	// Whoever changes a project with a role from one of these groups finishes first.
	rows, err := tx.Query(ctx, `SELECT g.id::text FROM groups g
		WHERE g.id IN (SELECT group_id FROM provider_groups)
			AND EXISTS (SELECT FROM group_members m WHERE m.group_id = g.id AND m.account_id = $1)
				<> EXISTS (SELECT FROM provider_groups p WHERE p.group_id = g.id AND p.provider_group = ANY($2))
		ORDER BY g.id FOR UPDATE`, id, person.groups)
	if err != nil {
		return 0, err
	}
	changed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(changed) == 0 {
		return groupSessionLife, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM group_members WHERE account_id = $1 AND group_id::text = ANY($2)
		AND group_id NOT IN (SELECT group_id FROM provider_groups WHERE provider_group = ANY($3))`, id, changed, person.groups); err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO group_members (group_id, account_id)
		SELECT DISTINCT group_id, $1::text FROM provider_groups WHERE group_id::text = ANY($2) AND provider_group = ANY($3)
		ON CONFLICT DO NOTHING`, id, changed, person.groups)
	return groupSessionLife, err
}

// setAdministrator never takes the rights from the last active administrator
// who can sign in.
func (o *openID) setAdministrator(ctx context.Context, tx pgx.Tx, id string, admin bool) error {
	if !admin {
		var is bool
		if err := tx.QueryRow(ctx, "SELECT administrator FROM users WHERE account_id = $1", id).Scan(&is); err != nil || !is {
			return err
		}
		if err := o.administratorLeft(ctx, tx, id); err == errLastAdministrator {
			slog.Warn("The last administrator who can sign in is in no administrator group at the provider, and stays an administrator")
			return nil
		} else if err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, "UPDATE users SET administrator = $2 WHERE account_id = $1 AND administrator <> $2", id, admin)
	return err
}

var errLastAdministrator = errors.New("no other active administrator can sign in")

// administratorLeft fails unless an active administrator other than this
// account can sign in.
func (o *openID) administratorLeft(ctx context.Context, tx pgx.Tx, except string) error {
	var left bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT FROM users u CROSS JOIN sign_in_settings s
			WHERE u.account_id <> $1 AND u.active AND u.administrator
				AND (s.passwords AND u.password_hash <> ''
					OR EXISTS (SELECT FROM oidc_links l WHERE l.account_id = u.account_id AND l.issuer = ANY($2))))`, except, o.issuers()).Scan(&left)
	if err == nil && !left {
		return errLastAdministrator
	}
	return err
}

// syncGroups gives the groups here that are mapped from any of these names the
// members that the provider's groups say (SCIM), if they count. It does the same with
// administrator rights, among the accounts that the provider manages. The
// caller holds lockAdministration.
func (o *openID) syncGroups(ctx context.Context, tx pgx.Tx, provider string, names []string) error {
	var decides, source string
	var admins []string
	if err := tx.QueryRow(ctx, "SELECT groups_provider, groups_source, administrator_groups FROM sign_in_settings").Scan(&decides, &source, &admins); err != nil {
		return err
	}
	if decides != provider || source != sourceSCIM {
		return nil
	}
	// Whoever changes a project with a role from one of these groups finishes first.
	rows, err := tx.Query(ctx, `SELECT id::text FROM groups
		WHERE id IN (SELECT group_id FROM provider_groups WHERE provider_group = ANY($1)) ORDER BY id FOR UPDATE`, names)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	const members = `SELECT p.group_id, m.account_id FROM provider_groups p
		JOIN scim_groups g ON g.provider = $2 AND g.name = p.provider_group JOIN scim_group_members m ON m.group_id = g.id
		WHERE p.group_id::text = ANY($1)`
	if _, err := tx.Exec(ctx, "DELETE FROM group_members WHERE group_id::text = ANY($1) AND (group_id, account_id) NOT IN ("+members+")", ids, provider); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO group_members (group_id, account_id) "+members+" ON CONFLICT DO NOTHING", ids, provider); err != nil {
		return err
	}
	if !slices.ContainsFunc(admins, func(name string) bool { return slices.Contains(names, name) }) {
		return nil
	}
	var taken bool
	if err := tx.QueryRow(ctx, `WITH now AS (
			SELECT s.account_id, s.account_id IN (SELECT m.account_id FROM scim_groups g JOIN scim_group_members m ON m.group_id = g.id
				WHERE g.provider = $1 AND g.name = ANY($2)) AS administrator
			FROM scim_users s WHERE s.provider = $1
		), changed AS (
			UPDATE users u SET administrator = now.administrator FROM now
			WHERE u.account_id = now.account_id AND u.administrator <> now.administrator RETURNING now.administrator
		) SELECT EXISTS (SELECT FROM changed WHERE NOT administrator)`, provider, admins).Scan(&taken); err != nil || !taken {
		return err
	}
	return o.administratorLeft(ctx, tx, "")
}

// mapGroups saves the parts of the settings about groups that were sent.
// The caller holds lockAdministration.
func (o *openID) mapGroups(ctx context.Context, tx pgx.Tx, in api.SignInChange) error {
	var before, after [2]string
	const chosen = "SELECT groups_provider, groups_source FROM sign_in_settings"
	if err := tx.QueryRow(ctx, chosen).Scan(&before[0], &before[1]); err != nil {
		return err
	}
	if in.Groups != nil {
		names, ids := []string{}, []string{}
		for _, m := range *in.Groups {
			names, ids = append(names, m.ProviderGroup), append(ids, m.GroupId)
		}
		// Wait for changes by hand to these groups. Later ones are refused.
		found, err := tx.Exec(ctx, "SELECT FROM groups WHERE id::text = ANY($1) AND built_in IS NULL ORDER BY id FOR UPDATE", ids)
		if err != nil {
			return err
		}
		slices.Sort(ids)
		if int(found.RowsAffected()) != len(slices.Compact(ids)) {
			return httpapi.Invalid(map[string]string{"groups": "Choose groups that exist and aren't built in."})
		}
		if _, err := tx.Exec(ctx, "DELETE FROM provider_groups"); err != nil {
			return err
		}
		for _, m := range *in.Groups {
			if _, err := tx.Exec(ctx, `INSERT INTO provider_groups (provider_group, group_id)
				SELECT $1::text, id FROM groups WHERE id::text = $2 ON CONFLICT DO NOTHING`, m.ProviderGroup, m.GroupId); err != nil {
				return err
			}
		}
	}
	if in.AdministratorGroups != nil {
		admins := append([]string{}, *in.AdministratorGroups...)
		slices.Sort(admins)
		if _, err := tx.Exec(ctx, "UPDATE sign_in_settings SET administrator_groups = $1", slices.Compact(admins)); err != nil {
			return err
		}
	}
	if in.GroupsProvider != nil {
		if _, err := tx.Exec(ctx, "UPDATE sign_in_settings SET groups_provider = $1", *in.GroupsProvider); err != nil {
			return err
		}
	}
	if in.GroupsSource != nil {
		if _, err := tx.Exec(ctx, "UPDATE sign_in_settings SET groups_source = $1", *in.GroupsSource); err != nil {
			return err
		}
	}
	if err := tx.QueryRow(ctx, chosen).Scan(&after[0], &after[1]); err != nil {
		return err
	}
	if after[1] == sourceSCIM {
		var names []string
		var works bool
		if err := tx.QueryRow(ctx, `SELECT ARRAY(SELECT name FROM scim_groups WHERE provider = $1),
			EXISTS (SELECT FROM scim_access WHERE provider = $1)`, after[0]).Scan(&names, &works); err != nil {
			return err
		}
		// It may stay when the token is gone, so that the rest can still be saved.
		if !works && after != before {
			return httpapi.Invalid(map[string]string{"groupsSource": "Make an access token for the provider first."})
		}
		if err := o.syncGroups(ctx, tx, after[0], names); err == errLastAdministrator {
			return httpapi.Invalid(map[string]string{"groupsSource": "The provider's groups would lock out the last administrator who can sign in."})
		} else if err != nil {
			return err
		}
	}
	// Sessions that began before must not outlast the ones that begin now.
	_, err := tx.Exec(ctx, `UPDATE sessions SET expires_at = least(expires_at, $1) WHERE issuer IS NOT NULL
		AND (EXISTS (SELECT FROM provider_groups) OR EXISTS (SELECT FROM sign_in_settings WHERE administrator_groups <> '{}'))`,
		time.Now().Add(groupSessionLife))
	return err
}

func checkGroups(in api.SignInChange) error {
	if in.GroupsSource != nil && !in.GroupsSource.Valid() {
		return httpapi.Invalid(map[string]string{"groupsSource": "Choose signIn or scim."})
	}
	if in.Groups != nil {
		if len(*in.Groups) > maxGroupMappings {
			return httpapi.Invalid(map[string]string{"groups": "Enter at most 500 groups."})
		}
		for _, m := range *in.Groups {
			if !validProviderGroup(m.ProviderGroup) {
				return httpapi.Invalid(map[string]string{"groups": "Enter the provider's group with 1 to 255 characters."})
			}
		}
	}
	if in.AdministratorGroups != nil {
		if len(*in.AdministratorGroups) > maxAdminGroups {
			return httpapi.Invalid(map[string]string{"administratorGroups": "Enter at most 100 groups."})
		}
		if slices.ContainsFunc(*in.AdministratorGroups, func(name string) bool { return !validProviderGroup(name) }) {
			return httpapi.Invalid(map[string]string{"administratorGroups": "Enter groups with 1 to 255 characters."})
		}
	}
	return nil
}

func readGroupMappings(ctx context.Context, db interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}) ([]api.ProviderGroup, error) {
	rows, err := db.Query(ctx, `SELECT p.provider_group, g.id::text FROM provider_groups p JOIN groups g ON g.id = p.group_id
		ORDER BY lower(p.provider_group), p.provider_group, lower(g.name)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (m api.ProviderGroup, err error) {
		return m, row.Scan(&m.ProviderGroup, &m.GroupId)
	})
}
