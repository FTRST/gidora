package auth

import (
	"context"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

const maxDomains = 100

var errNoPasswords = httpapi.Fail(403, "Passwords are turned off. Sign in through your provider.")

// AllowPasswords is the way back in when the provider no longer works.
func AllowPasswords(ctx context.Context, db *pgxpool.Pool) error {
	_, err := db.Exec(ctx, "UPDATE sign_in_settings SET passwords = true")
	return err
}

// passwordsAllowed also keeps the setting from changing until tx ends.
func passwordsAllowed(ctx context.Context, tx interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) error {
	var on bool
	err := tx.QueryRow(ctx, "SELECT passwords FROM sign_in_settings FOR SHARE").Scan(&on)
	if err == nil && !on {
		return errNoPasswords
	}
	return err
}

// viaProvider says whether the request's session began at the provider that is set now.
func (o *openID) viaProvider(ctx context.Context, r *http.Request) (bool, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil || o.config.Issuer == "" {
		return false, nil
	}
	var is bool
	err = o.accounts.DB.QueryRow(ctx, "SELECT EXISTS (SELECT FROM sessions WHERE token_hash = $1 AND issuer = $2 AND expires_at > now())",
		hashSecret(cookie.Value), o.config.Issuer).Scan(&is)
	return is, err
}

func (o *openID) getSettings(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	out := api.SignInSettings{Provider: o.config.Name}
	err := o.accounts.DB.QueryRow(r.Context(), "SELECT passwords, account_domains, administrator_groups FROM sign_in_settings").Scan(&out.Passwords, &out.AccountDomains, &out.AdministratorGroups)
	if err != nil {
		return err
	}
	if out.Groups, err = readGroupMappings(r.Context(), o.accounts.DB); err != nil {
		return err
	}
	if out.ViaProvider, err = o.viaProvider(r.Context(), r); err != nil {
		return err
	}
	httpapi.JSON(w, 200, out)
	return nil
}

func (o *openID) changeSettings(w http.ResponseWriter, r *http.Request, u User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminOnly
	}
	body, err := httpapi.Read[api.SignInChange](w, r)
	if err != nil {
		return err
	}
	domains := []string{}
	for _, d := range body.AccountDomains {
		d = strings.ToLower(strings.TrimSpace(d))
		if !validDomain(d) {
			return httpapi.Invalid(map[string]string{"accountDomains": "Enter domains such as example.com."})
		}
		if !slices.Contains(domains, d) {
			domains = append(domains, d)
		}
	}
	if len(domains) > maxDomains {
		return httpapi.Invalid(map[string]string{"accountDomains": "Enter at most 100 domains."})
	}
	if err := checkGroups(body); err != nil {
		return err
	}
	ctx := r.Context()
	via, err := o.viaProvider(ctx, r)
	if err != nil {
		return err
	}
	err = o.accounts.administer(ctx, u, func(tx pgx.Tx) error {
		// The lock also waits for sign-ins with a password that already began.
		var had bool
		if err := tx.QueryRow(ctx, "SELECT passwords FROM sign_in_settings FOR UPDATE").Scan(&had); err != nil {
			return err
		}
		if had && !body.Passwords {
			// Whoever turns passwords off has just shown that the provider works.
			if !via {
				return httpapi.Fail(409, "Sign in through the provider first, to be sure that it works.")
			}
			if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE issuer IS NULL"); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "UPDATE users SET reset_hash = NULL, reset_until = NULL WHERE reset_hash IS NOT NULL"); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE sign_in_settings SET passwords = $1, account_domains = $2", body.Passwords, domains); err != nil {
			return err
		}
		return mapGroups(ctx, tx, body)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func validDomain(d string) bool {
	if len(d) > 253 || !strings.Contains(d, ".") {
		return false
	}
	a, err := mail.ParseAddress("someone@" + d)
	return err == nil && a.Address == "someone@"+d && !strings.ContainsAny(d, "[]@*")
}

// newAccount makes an account for someone whose verified address is in one of
// the allowed domains. It finds no rows if there may be none, or if another
// request has just made it.
func newAccount(ctx context.Context, tx pgx.Tx, person *identity) (id string, err error) {
	a, err := mail.ParseAddress(person.email)
	if err != nil || a.Address != person.email {
		return "", pgx.ErrNoRows
	}
	at := strings.LastIndexByte(person.email, '@')
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, person.name))
	if name == "" || utf8.RuneCountInString(name) > 255 {
		name = person.email[:at]
	}
	err = tx.QueryRow(ctx, `INSERT INTO users (email, display_name, password_hash)
		SELECT $1, $2, '' FROM sign_in_settings WHERE $3 = ANY(account_domains)
		ON CONFLICT DO NOTHING RETURNING account_id`, person.email, name, strings.ToLower(person.email[at+1:])).Scan(&id)
	return id, err
}
