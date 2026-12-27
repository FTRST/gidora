package auth

import (
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const oauthPath = "/rest/gidora/1/oauth/"

var scopes = []string{"read:jira-work", "write:jira-work", "read:jira-user", "manage:jira-project", "manage:jira-configuration", "manage:jira-webhook", "send:gidora-development", "offline_access"}
var missingProgram = httpapi.Fail(404, "Program not found.")

func (s *Service) OAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.discovery)
	mux.HandleFunc("POST /oauth/token", httpapi.Handle(s.exchange))
	mux.HandleFunc("POST /oauth/revoke", httpapi.Handle(s.exchange))
	for pattern, handler := range map[string]func(http.ResponseWriter, *http.Request, User) error{
		"GET " + oauthPath + "apps":                    s.programs,
		"POST " + oauthPath + "apps":                   s.saveProgram,
		"PUT " + oauthPath + "apps/{clientId}":         s.saveProgram,
		"DELETE " + oauthPath + "apps/{clientId}":      s.saveProgram,
		"POST " + oauthPath + "apps/{clientId}/secret": s.saveProgram,
		"GET " + oauthPath + "grants":                  s.grants,
		"DELETE " + oauthPath + "grants/{clientId}":    s.grants,
		"POST " + oauthPath + "consent":                s.consent,
	} {
		mux.HandleFunc(pattern, s.Require(signedInOnly(handler)))
	}
}

func (s *Service) discovery(w http.ResponseWriter, r *http.Request) {
	base := s.Origin(r)
	httpapi.JSON(w, 200, map[string]any{
		"issuer": base, "authorization_endpoint": base + "/oauth/authorize", "token_endpoint": base + "/oauth/token", "revocation_endpoint": base + "/oauth/revoke",
		"authorization_response_iss_parameter_supported": true,
		"response_types_supported":                       []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported": []string{"S256"}, "scopes_supported": scopes,
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_basic", "client_secret_post"},
	})
}

const programColumns = "id,name,description,redirects,scopes,active,secret_hash IS NOT NULL"

func programFields(p *api.Program) []any {
	return []any{&p.Id, &p.Name, &p.Description, &p.Redirects, &p.Scopes, &p.Active, &p.Confidential}
}

func (s *Service) programs(w http.ResponseWriter, r *http.Request, u User) error {
	if !u.Administrator {
		return adminOnly
	}
	rows, err := s.DB.Query(r.Context(), "SELECT "+programColumns+", (SELECT count(*) FROM live_app_webhooks WHERE client=oauth_apps.id) FROM oauth_apps ORDER BY name,id")
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (p api.Program, err error) {
		err = row.Scan(append(programFields(&p), &p.WebhookCount)...)
		return
	})
	if err == nil {
		httpapi.JSON(w, 200, all)
	}
	return err
}

func duplicates(values []string) bool {
	seen := map[string]bool{}
	for _, v := range values {
		if seen[v] {
			return true
		}
		seen[v] = true
	}
	return false
}

func subset(asked, allowed []string) bool {
	for _, scope := range asked {
		if !slices.Contains(allowed, scope) {
			return false
		}
	}
	return true
}

func validateProgram(p api.ProgramDetails) error {
	bad := map[string]string{}
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 100 || strings.ContainsRune(p.Name, 0) {
		bad["name"] = "Enter a name of up to 100 characters."
	}
	if utf8.RuneCountInString(p.Description) > 1000 || strings.ContainsRune(p.Description, 0) {
		bad["description"] = "Use up to 1000 characters."
	}
	if duplicates(p.Scopes) || duplicates(p.Redirects) {
		return httpapi.Fail(400, "Remove duplicate scopes or addresses.")
	}
	if len(p.Scopes) == 0 || len(p.Scopes) > len(scopes) || !subset(p.Scopes, scopes) {
		bad["scopes"] = "Choose supported scopes."
	}
	if len(p.Redirects) == 0 || len(p.Redirects) > 10 {
		bad["redirects"] = "Enter one to ten addresses."
	}
	for _, raw := range p.Redirects {
		if !validRedirect(raw) {
			bad["redirects"] = "Enter a secure return address."
		}
	}
	if len(bad) > 0 {
		return httpapi.Invalid(bad)
	}
	return nil
}

func validRedirect(raw string) bool {
	if len(raw) > 2048 || strings.ContainsAny(raw, "#\\") || strings.IndexFunc(raw, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.Contains(u.Host, "%") || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil || port == 0 {
			return false
		}
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || q.Has("code") || q.Has("state") || q.Has("error") || q.Has("iss") {
		return false
	}
	return strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}

// WebhookOrigin checks the same address rules as consent, without the
// loopback exception. A missing HTTPS port means 443.
func WebhookOrigin(raw string, registered []string) bool {
	if !validRedirect(raw) || !strings.HasPrefix(raw, "https://") {
		return false
	}
	u, _ := url.Parse(raw)
	host := strings.TrimSuffix(u.Hostname(), ".")
	ip, _ := netip.ParseAddr(host)
	if ip.Unmap().IsLoopback() || strings.EqualFold(host, "localhost") {
		return false
	}
	port := func(u *url.URL) string {
		if u.Port() == "" {
			return "443"
		}
		return strings.TrimLeft(u.Port(), "0")
	}
	for _, dest := range registered {
		v, err := url.Parse(dest)
		if err == nil && v.Scheme == "https" && strings.EqualFold(u.Hostname(), v.Hostname()) && port(u) == port(v) {
			return true
		}
	}
	return false
}

func acceptsRedirect(raw string, registered []string) bool {
	if !validRedirect(raw) {
		return false
	}
	if slices.Contains(registered, raw) {
		return true
	}
	if !strings.HasPrefix(raw, "http://") {
		return false
	}
	withoutPort := func(s string) string {
		u, _ := url.Parse(s)
		return strings.Replace(s, u.Host, strings.TrimSuffix(u.Host, ":"+u.Port()), 1)
	}
	for _, dest := range registered {
		if withoutPort(dest) == withoutPort(raw) {
			return true
		}
	}
	return false
}

func (s *Service) saveProgram(w http.ResponseWriter, r *http.Request, u User) error {
	ctx := r.Context()
	id := r.PathValue("clientId")
	renew := id != "" && r.Method == "POST"
	var d api.ProgramDetails
	var out api.Program
	if !u.Administrator {
		return adminOnly
	}
	if !renew && r.Method != "DELETE" {
		var err error
		d, err = httpapi.Read[api.ProgramDetails](w, r)
		if err != nil {
			return err
		}
		d.Name = strings.TrimSpace(d.Name)
		if err = validateProgram(d); err != nil {
			return err
		}
	}
	status := 200
	err := s.administer(ctx, u, func(tx pgx.Tx) error {
		var hash []byte
		if renew || id == "" && d.Confidential {
			secret := "ocs_" + newSecret()
			out.Secret = &secret
			hash = hashSecret(secret)
		}
		var row pgx.Row
		switch {
		case id == "":
			status = 201
			row = tx.QueryRow(ctx, `INSERT INTO oauth_apps(name,description,redirects,scopes,active,secret_hash)
 SELECT $1,$2,$3,$4,$5,$6 WHERE (SELECT count(*) FROM oauth_apps)<100 RETURNING `+programColumns, d.Name, d.Description, d.Redirects, d.Scopes, d.Active, hash)
		case renew:
			row = tx.QueryRow(ctx, `UPDATE oauth_apps SET secret_hash=$2 WHERE id=$1 AND secret_hash IS NOT NULL RETURNING `+programColumns, id, hash)
		case r.Method == "DELETE":
			status = 204
			var locked string
			if err := tx.QueryRow(ctx, "SELECT id FROM oauth_apps WHERE id=$1 FOR UPDATE", id).Scan(&locked); err == pgx.ErrNoRows {
				return missingProgram
			} else if err != nil {
				return err
			}
			for {
				done, err := tx.Exec(ctx, `DELETE FROM development WHERE id IN (SELECT id FROM development WHERE client=$1 LIMIT 200)`, id)
				if err != nil {
					return err
				}
				if done.RowsAffected() < 200 {
					break
				}
			}
			row = tx.QueryRow(ctx, "DELETE FROM oauth_apps WHERE id=$1 RETURNING "+programColumns, id)
		default:
			row = tx.QueryRow(ctx, `UPDATE oauth_apps SET name=$2,description=$3,redirects=$4,scopes=$5,active=$6,revision=gen_random_uuid()::text
 WHERE id=$1 AND (secret_hash IS NOT NULL)=$7 RETURNING `+programColumns, id, d.Name, d.Description, d.Redirects, d.Scopes, d.Active, d.Confidential)
		}
		err := row.Scan(programFields(&out)...)
		if err == pgx.ErrNoRows {
			if id == "" {
				return httpapi.Fail(400, "There are already 100 programs.")
			}
			return missingProgram
		}
		if err == nil && r.Method == "PUT" {
			_, err = tx.Exec(ctx, "DELETE FROM oauth_grants WHERE client=$1", id)
		}
		return err
	})
	if err != nil {
		return err
	}
	if status == 204 {
		w.WriteHeader(status)
	} else {
		httpapi.JSON(w, status, out)
	}
	return nil
}

func (s *Service) grants(w http.ResponseWriter, r *http.Request, u User) error {
	if r.Method == "DELETE" {
		done, err := s.DB.Exec(r.Context(), "DELETE FROM oauth_grants WHERE account_id=$1 AND client=$2", u.AccountID, r.PathValue("clientId"))
		if err != nil {
			return err
		}
		if done.RowsAffected() == 0 {
			return missingProgram
		}
		w.WriteHeader(204)
		return nil
	}
	rows, err := s.DB.Query(r.Context(), `SELECT client,name,g.scopes,last_used, (SELECT count(*) FROM live_app_webhooks WHERE grant_id=g.id) FROM oauth_grants g JOIN oauth_apps a ON a.id=g.client
 WHERE account_id=$1 AND touched>now()-interval '90 days' ORDER BY name,client`, u.AccountID)
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (g api.ProgramGrant, err error) {
		err = row.Scan(&g.Id, &g.Name, &g.Scopes, &g.LastUsed, &g.WebhookCount)
		if g.LastUsed != nil {
			*g.LastUsed = g.LastUsed.UTC()
		}
		return
	})
	if err == nil {
		httpapi.JSON(w, 200, all)
	}
	return err
}
