package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const (
	provisioningPath = "/rest/gidora/1/provisioning"
	scimTokenPrefix  = "gidora_scim_"
	// How long a replaced token can go on working, to enter the new one meanwhile.
	oldTokenLife = 24 * time.Hour
)

// provisioningRoutes lets administrators decide which providers may manage accounts.
func (o *openID) provisioningRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+provisioningPath, o.accounts.Require(signedInOnly(o.listProvisioning)))
	mux.HandleFunc("POST "+provisioningPath+"/{providerId}/token", o.accounts.Require(signedInOnly(o.newScimToken)))
	mux.HandleFunc("DELETE "+provisioningPath+"/{providerId}", o.accounts.Require(signedInOnly(o.removeScimToken)))
}

// listProvisioning shows every provider that is set up, and former ones that
// still have a token or accounts.
func (o *openID) listProvisioning(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	rows, err := o.accounts.DB.Query(r.Context(), `SELECT coalesce(a.provider, m.provider), coalesce(m.accounts, 0), a.created_at,
			CASE WHEN a.old_until > now() THEN a.old_until END, a.called_at, a.problem, a.problem_at
		FROM scim_access a FULL JOIN (SELECT provider, count(*) AS accounts FROM scim_users GROUP BY provider) m USING (provider)
		ORDER BY 1`)
	if err != nil {
		return err
	}
	saved, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p api.Provisioning, err error) {
		return p, row.Scan(&p.Id, &p.Accounts, &p.TokenCreated, &p.OldTokenUntil, &p.LastCall, &p.Problem, &p.ProblemAt)
	})
	if err != nil {
		return err
	}
	out, known := []api.Provisioning{}, map[string]int{}
	for i, p := range o.providers {
		out = append(out, api.Provisioning{Id: p.ID, Name: p.Name, Available: true})
		known[p.ID] = i
	}
	for _, p := range saved {
		p.Name = o.name(p.Id)
		if i, ok := known[p.Id]; ok {
			p.Available = true
			out[i] = p
		} else {
			out = append(out, p)
		}
	}
	httpapi.JSON(w, 200, out)
	return nil
}

func (o *openID) newScimToken(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	body, err := httpapi.Read[api.NewProvisioningToken](w, r)
	if err != nil {
		return err
	}
	id := r.PathValue("providerId")
	if o.provider(id) == nil {
		return httpapi.Fail(404, "The sign-in provider was not found.")
	}
	token := scimTokenPrefix + newSecret()
	err = o.accounts.administer(r.Context(), u, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `INSERT INTO scim_access (provider, token_hash) VALUES ($1, $2)
			ON CONFLICT (provider) DO UPDATE SET token_hash = excluded.token_hash, created_at = now(),
				old_hash = CASE WHEN $3 THEN scim_access.token_hash END,
				old_until = CASE WHEN $3 THEN now() + make_interval(secs => $4) END`, id, hashSecret(token), body.KeepOld, oldTokenLife.Seconds())
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, 201, api.CreatedProvisioningToken{Token: token})
	return nil
}

// removeScimToken ends the provider's access. Accounts and groups stay as they
// are, and with release the provider also stops managing them.
func (o *openID) removeScimToken(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	release, err := httpapi.Bool(r.URL.Query(), "release")
	if err != nil {
		return err
	}
	ctx, id := r.Context(), r.PathValue("providerId")
	err = o.accounts.administer(ctx, u, func(tx pgx.Tx) error {
		return removeProvisioning(ctx, tx, id, release)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func removeProvisioning(ctx context.Context, tx pgx.Tx, id string, release bool) error {
	tables := []string{"scim_access"}
	if release {
		tables = append(tables, "scim_users", "scim_groups")
	}
	var removed int64
	for _, table := range tables {
		tag, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE provider = $1", id)
		if err != nil {
			return err
		}
		removed += tag.RowsAffected()
	}
	if removed == 0 {
		return httpapi.Fail(404, "This provider has no access token.")
	}
	return nil
}
