package auth

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// Routes adds the sign-in, token and current-user operations.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /rest/gidora/1/session", httpapi.Handle(s.getSession))
	mux.HandleFunc("POST /rest/gidora/1/session", httpapi.Handle(s.signIn))
	mux.HandleFunc("DELETE /rest/gidora/1/session", httpapi.Handle(s.signOut))
	mux.HandleFunc("GET /rest/gidora/1/tokens", s.Require(signedInOnly(s.listTokens)))
	mux.HandleFunc("POST /rest/gidora/1/tokens", s.Require(signedInOnly(s.createToken)))
	mux.HandleFunc("DELETE /rest/gidora/1/tokens/{tokenId}", s.Require(signedInOnly(s.deleteToken)))
	mux.HandleFunc("GET /rest/api/3/myself", s.Require(func(w http.ResponseWriter, r *http.Request, u User) error {
		httpapi.JSON(w, http.StatusOK, u.API(s.Origin(r), u))
		return nil
	}))
}

func (s *Service) session(r *http.Request, u User) api.Session {
	user := u.API(s.Origin(r), u)
	return api.Session{SignedIn: true, Administrator: u.Administrator, User: &user}
}

func (s *Service) getSession(w http.ResponseWriter, r *http.Request) error {
	user, ok, err := s.user(r)
	if err != nil {
		return err
	}
	if !ok {
		httpapi.JSON(w, http.StatusOK, api.Session{})
		return nil
	}
	httpapi.JSON(w, http.StatusOK, s.session(r, user))
	return nil
}

func (s *Service) signIn(w http.ResponseWriter, r *http.Request) error {
	details, err := httpapi.Read[api.SignInDetails](w, r)
	if err != nil {
		return err
	}
	user, found, err := s.one(r.Context(), "SELECT "+Columns+" FROM users u WHERE lower(u.email) = lower($1) AND u.active", strings.TrimSpace(details.Email))
	if err != nil {
		return err
	}
	hash := noPassword
	if found {
		if err := s.DB.QueryRow(r.Context(), "SELECT password_hash FROM users WHERE account_id = $1", user.AccountID).Scan(&hash); err != nil {
			return err
		}
	}
	// Older accounts could set passwords of up to 1000 characters.
	if len(details.Password) > 4*1000 || !passwordMatches(details.Password, hash) || !found {
		return httpapi.Fail(http.StatusUnauthorized, "The email address or password is wrong.")
	}

	secret := newSecret()
	expires := time.Now().Add(sessionLife)
	batch := &pgx.Batch{}
	batch.Queue("DELETE FROM sessions WHERE expires_at < now()")
	// Lock the account and recheck the hash in case a reset raced sign-in.
	batch.Queue(`INSERT INTO sessions (token_hash, account_id, expires_at)
		SELECT $1, account_id, $3 FROM users WHERE account_id = $2 AND active AND password_hash = $4 FOR SHARE`,
		hashSecret(secret), user.AccountID, expires, hash).Exec(func(tag pgconn.CommandTag) error {
		if tag.RowsAffected() == 0 {
			return errSignIn
		}
		return nil
	})
	if err := s.DB.SendBatch(r.Context(), batch).Close(); err != nil {
		return err
	}
	s.setCookie(w, r, secret, int(sessionLife.Seconds()))
	httpapi.JSON(w, http.StatusOK, s.session(r, user))
	return nil
}

func (s *Service) signOut(w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(cookieName); err == nil {
		if _, err := s.DB.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash = $1", hashSecret(cookie.Value)); err != nil {
			return err
		}
	}
	s.setCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: strings.HasPrefix(s.Origin(r), "https://"),
	})
}

// signedInOnly refuses API tokens, so a leaked token can't make more tokens.
func signedInOnly(h func(http.ResponseWriter, *http.Request, User) error) func(http.ResponseWriter, *http.Request, User) error {
	return func(w http.ResponseWriter, r *http.Request, u User) error {
		if r.Header.Get("Authorization") != "" {
			return httpapi.Fail(http.StatusForbidden, "Sign in through the web app to do this.")
		}
		return h(w, r, u)
	}
}

func (s *Service) listTokens(w http.ResponseWriter, r *http.Request, u User) error {
	rows, err := s.DB.Query(r.Context(), "SELECT id::text, name, created_at, last_used_at FROM api_tokens WHERE account_id = $1 ORDER BY id DESC", u.AccountID)
	if err != nil {
		return err
	}
	tokens, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (t api.ApiToken, err error) {
		err = row.Scan(&t.Id, &t.Name, &t.Created, &t.LastUsed)
		return t, err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, tokens)
	return nil
}

func (s *Service) createToken(w http.ResponseWriter, r *http.Request, u User) error {
	details, err := httpapi.Read[api.NewApiToken](w, r)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(details.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return httpapi.Invalid(map[string]string{"name": "Enter a name of up to 100 characters."})
	}
	created := api.CreatedApiToken{Name: name, Token: tokenPrefix + newSecret()}
	err = s.DB.QueryRow(r.Context(), `INSERT INTO api_tokens (account_id, name, token_hash)
		SELECT account_id, $2, $3 FROM users WHERE account_id = $1 AND active FOR SHARE RETURNING id::text`,
		u.AccountID, name, hashSecret(created.Token)).Scan(&created.Id)
	if err == pgx.ErrNoRows {
		return errSignIn
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, created)
	return nil
}

func (s *Service) deleteToken(w http.ResponseWriter, r *http.Request, u User) error {
	id, err := strconv.ParseInt(r.PathValue("tokenId"), 10, 64)
	if err != nil {
		id = 0 // no token has it
	}
	done, err := s.DB.Exec(r.Context(), "DELETE FROM api_tokens WHERE id = $1 AND account_id = $2", id, u.AccountID)
	if err != nil {
		return err
	}
	if done.RowsAffected() == 0 {
		return httpapi.Fail(http.StatusNotFound, "The API token was not found.")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
