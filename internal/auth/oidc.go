package auth

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/httpapi"
	"golang.org/x/oauth2"
)

const (
	oidcPath     = "/rest/gidora/1/oidc"
	callbackPath = oidcPath + "/callback"
	settingsPath = "/rest/gidora/1/sign-in-settings"
	attemptLife  = 10 * time.Minute
)

// OIDCRoutes registers sign-in and link operations without contacting the provider.
func (s *Service) OIDCRoutes(mux *http.ServeMux, origin string, c OIDCConfig) error {
	enabled := c != (OIDCConfig{})
	if enabled {
		if strings.TrimSpace(c.ClientID) == "" || c.Issuer == "" {
			return errors.New("set both GIDORA_OIDC_ISSUER and GIDORA_OIDC_CLIENT_ID for OpenID Connect")
		}
		if origin == "" {
			return errors.New("set GIDORA_URL for OpenID Connect")
		}
		if !secureEndpoint(c.Issuer) || strings.Contains(c.Issuer, "?") {
			return errors.New("GIDORA_OIDC_ISSUER must be an HTTPS issuer URL without query or fragment (HTTP allowed on loopback)")
		}
		if c.Name == "" {
			c.Name = "single sign-on"
		}
		if c.GroupsClaim == "" {
			c.GroupsClaim = "groups"
		}
	}
	o := &openID{accounts: s, config: c, redirect: origin + callbackPath}
	mux.HandleFunc("GET "+oidcPath, httpapi.Handle(func(w http.ResponseWriter, r *http.Request) error {
		var passwords bool
		if err := s.DB.QueryRow(r.Context(), "SELECT passwords FROM sign_in_settings").Scan(&passwords); err != nil {
			return err
		}
		info := map[string]any{"enabled": enabled, "passwords": passwords}
		if enabled {
			info["name"] = c.Name
		}
		httpapi.JSON(w, 200, info)
		return nil
	}))
	mux.HandleFunc("GET "+oidcPath+"/start", httpapi.Handle(o.start))
	mux.HandleFunc("GET "+oidcPath+"/link", s.Require(signedInOnly(o.linkInfo)))
	mux.HandleFunc("DELETE "+oidcPath+"/link", s.Require(signedInOnly(o.unlink)))
	mux.HandleFunc("GET "+settingsPath, s.Require(signedInOnly(o.getSettings)))
	mux.HandleFunc("PUT "+settingsPath, s.Require(signedInOnly(o.changeSettings)))
	mux.HandleFunc("GET "+callbackPath, httpapi.Handle(o.callback))
	return nil
}

func oidcFailure(w http.ResponseWriter, r *http.Request, code, reason string) error {
	slog.Warn("OpenID sign-in failed", "reason", reason)
	http.Redirect(w, r, "/sign-in?error=oidc-"+code, http.StatusFound)
	return nil
}

func (o *openID) cookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{
		Name: "gidora_oidc", Value: value, Path: callbackPath, MaxAge: age,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(o.redirect, "https://"),
	})
}

func localReturn(path string) bool {
	// Leave room for state, nonce, verifier and base64 expansion in a 4 KiB cookie.
	if len(path) > 2500 || !strings.HasPrefix(path, "/") {
		return false
	}
	decoded, err := url.PathUnescape(path)
	return err == nil && !strings.HasPrefix(decoded, "//") && !strings.Contains(decoded, "\\") && strings.IndexFunc(decoded, unicode.IsControl) < 0
}

func (o *openID) start(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	if o.config.Issuer == "" {
		return oidcFailure(w, r, "unavailable", "disabled")
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	dest := q.Get("return")
	if !q.Has("return") {
		dest = "/"
	}
	if err != nil || len(q["return"]) > 1 || !localReturn(dest) {
		return oidcFailure(w, r, "refused", "invalid return path")
	}
	ctx := oidc.ClientContext(r.Context(), providerHTTP)
	p, err := o.discover(ctx)
	if err != nil {
		return oidcFailure(w, r, "unavailable", "discovery")
	}
	state, nonce, verifier := newSecret(), newSecret(), oauth2.GenerateVerifier()
	value := strings.Join([]string{state, nonce, verifier, base64.RawURLEncoding.EncodeToString([]byte(dest))}, ".")
	batch := &pgx.Batch{}
	batch.Queue("DELETE FROM oidc_attempts WHERE expires_at <= now()")
	batch.Queue("INSERT INTO oidc_attempts (cookie_hash, expires_at) VALUES ($1, $2)", o.attemptHash(value), time.Now().Add(attemptLife))
	if err := o.accounts.DB.SendBatch(ctx, batch).Close(); err != nil {
		return oidcFailure(w, r, "unavailable", "saving attempt")
	}
	o.cookie(w, value, int(attemptLife.Seconds()))
	http.Redirect(w, r, p.client.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), http.StatusFound)
	return nil
}

func (o *openID) attemptHash(value string) []byte {
	return hashSecret(o.config.Issuer + "\x00" + o.config.ClientID + "\x00" + o.redirect + "\x00" + value)
}

func (o *openID) callback(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	o.cookie(w, "", -1)
	if o.config.Issuer == "" {
		return oidcFailure(w, r, "unavailable", "disabled")
	}
	cookie, err := r.Cookie("gidora_oidc")
	if err != nil {
		return oidcFailure(w, r, "expired", "missing cookie")
	}
	ctx := oidc.ClientContext(r.Context(), providerHTTP)
	tag, err := o.accounts.DB.Exec(ctx, "DELETE FROM oidc_attempts WHERE cookie_hash = $1 AND expires_at > now()", o.attemptHash(cookie.Value))
	if err != nil {
		return oidcFailure(w, r, "unavailable", "reading attempt")
	}
	parts := strings.Split(cookie.Value, ".")
	if tag.RowsAffected() != 1 || len(parts) != 4 {
		return oidcFailure(w, r, "expired", "unknown or expired attempt")
	}
	state, nonce, verifier := parts[0], parts[1], parts[2]
	dest, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || !localReturn(string(dest)) {
		return oidcFailure(w, r, "refused", "invalid return path")
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["state"]) != 1 || subtle.ConstantTimeCompare([]byte(state), []byte(q.Get("state"))) != 1 {
		return oidcFailure(w, r, "refused", "state")
	}
	if q.Has("iss") && (len(q["iss"]) != 1 || q.Get("iss") != o.config.Issuer) {
		return oidcFailure(w, r, "refused", "response issuer")
	}
	if q.Has("error") || len(q["code"]) != 1 || q.Get("code") == "" {
		return oidcFailure(w, r, "refused", "authorization")
	}
	p, err := o.discover(ctx)
	if err != nil {
		return oidcFailure(w, r, "unavailable", "discovery")
	}
	tokens, err := p.client.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		return oidcFailure(w, r, "refused", "code exchange")
	}
	raw, _ := tokens.Extra("id_token").(string)
	person, err := p.verify(ctx, raw, o.config.Issuer, nonce, o.config.GroupsClaim)
	if err != nil {
		return oidcFailure(w, r, "refused", "ID token")
	}
	err = o.accounts.startSession(w, r, person.issuer, func(tx pgx.Tx) (string, time.Duration, error) {
		// Another administrator may be signing in and losing the rights too.
		if err := lockAdministration(ctx, tx); err != nil {
			return "", 0, err
		}
		id, err := linkedAccount(ctx, tx, person)
		if err != nil {
			return "", 0, err
		}
		life, err := o.followGroups(ctx, tx, id, person)
		return id, life, err
	})
	switch err {
	case nil:
		http.Redirect(w, r, string(dest), http.StatusFound)
		return nil
	case errInactive, errNoAccount, errUnverified:
		return oidcFailure(w, r, err.Error(), err.Error())
	default:
		return oidcFailure(w, r, "unavailable", "saving session")
	}
}

var (
	errInactive   = errors.New("inactive")
	errNoAccount  = errors.New("no-account")
	errUnverified = errors.New("unverified")
)

func linkedAccount(ctx context.Context, tx pgx.Tx, person *identity) (string, error) {
	var id string
	var active bool
	// Lock users first, as when removing a link. The lock allows changing the
	// row, and lets others who hold a group refer to the account meanwhile.
	err := tx.QueryRow(ctx, `SELECT account_id, active FROM users JOIN oidc_links USING (account_id)
		WHERE issuer = $1 AND subject = $2 FOR NO KEY UPDATE`, person.issuer, person.subject).Scan(&id, &active)
	if err == nil && !active {
		return "", errInactive
	}
	if err != pgx.ErrNoRows {
		return id, err
	}

	if !person.verified {
		return "", errUnverified
	}
	if person.email == "" {
		return "", errNoAccount
	}
	// users_email is unique on lower(email). Both ends of the link are unique too.
	find := func() error {
		return tx.QueryRow(ctx, "SELECT account_id, active FROM users WHERE lower(email) = lower($1) FOR NO KEY UPDATE", person.email).Scan(&id, &active)
	}
	err = find()
	if err == pgx.ErrNoRows {
		active = true
		if id, err = newAccount(ctx, tx, person); err == pgx.ErrNoRows {
			err = find()
		}
	}
	if err == pgx.ErrNoRows {
		return "", errNoAccount
	}
	if err != nil {
		return "", err
	}
	if !active {
		return "", errInactive
	}
	tag, err := tx.Exec(ctx, "INSERT INTO oidc_links (issuer, subject, account_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING", person.issuer, person.subject, id)
	if err == nil && tag.RowsAffected() == 0 {
		// The same person may have finished in another tab just before.
		var same bool
		err = tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM oidc_links WHERE issuer = $1 AND subject = $2 AND account_id = $3)", person.issuer, person.subject, id).Scan(&same)
		if err == nil && !same {
			return "", errNoAccount
		}
	}
	return id, err
}
