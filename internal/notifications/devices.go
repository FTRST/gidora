package notifications

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/push"
)

const mostDevices = 10

func (s service) deviceRoutes(mux *http.ServeMux) {
	const path = "/rest/gidora/1/devices"
	mux.HandleFunc("GET "+path, s.RequireSession(s.getDevices))
	mux.HandleFunc("PUT "+path, s.RequireSession(s.setDevice))
	mux.HandleFunc("DELETE "+path+"/{id}", s.RequireSession(s.removeDevice))
	mux.HandleFunc("GET /rest/gidora/1/device-settings", s.RequireSession(s.getDeviceSettings))
	mux.HandleFunc("PUT /rest/gidora/1/device-settings", s.RequireSession(s.setDeviceSettings))
}

var alertsOff = httpapi.Fail(http.StatusConflict, "Alerts on devices are turned off for this server.")

func (s service) getDevices(w http.ResponseWriter, r *http.Request, u auth.User, session auth.Session) error {
	out := api.Devices{}
	var enabled bool
	var private []byte
	if err := s.DB.QueryRow(r.Context(), "SELECT enabled, private_key FROM push_settings").Scan(&enabled, &private); err != nil {
		return err
	}
	if enabled {
		key, err := push.ReadKey(private)
		if err != nil {
			return err
		}
		public, err := key.Public()
		if err != nil {
			return err
		}
		out.Key = &public
	}
	rows, err := s.DB.Query(r.Context(), `SELECT d.id::text, d.name, d.created_at, d.session_hash = $2
		FROM push_devices d JOIN sessions s ON s.token_hash = d.session_hash
		WHERE s.account_id = $1 AND s.expires_at > now() ORDER BY d.id DESC`, u.AccountID, session.Hash)
	if err != nil {
		return err
	}
	if out.Devices, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (d api.Device, err error) {
		err = row.Scan(&d.Id, &d.Name, &d.Created, &d.Current)
		d.Created = d.Created.UTC()
		return d, err
	}); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// setDevice lets the browser that asks show alerts. It takes the place of what
// the session or the browser had before.
func (s service) setDevice(w http.ResponseWriter, r *http.Request, u auth.User, session auth.Session) error {
	in, err := httpapi.Read[api.NewDevice](w, r)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsFunc(name, unicode.IsControl) {
		return httpapi.Invalid(map[string]string{"name": "Send a name of up to 100 characters."})
	}
	// Some browsers pad their keys, which means nothing.
	decode := func(text string) []byte {
		data, _ := base64.RawURLEncoding.DecodeString(strings.TrimRight(text, "="))
		return data
	}
	d := push.Device{Endpoint: in.Endpoint, PublicKey: decode(in.P256dh), Secret: decode(in.Auth)}
	if d.Check() != nil {
		return httpapi.Invalid(map[string]string{"endpoint": "Send the subscription that the browser returned."})
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// One at a time for each account, so that the count is right.
		if _, err := tx.Exec(ctx, "SELECT FROM users WHERE account_id = $1 FOR NO KEY UPDATE", u.AccountID); err != nil {
			return err
		}
		var enabled bool
		if err := tx.QueryRow(ctx, "SELECT enabled FROM push_settings").Scan(&enabled); err != nil {
			return err
		}
		if !enabled {
			return alertsOff
		}
		if _, err := tx.Exec(ctx, "DELETE FROM push_devices WHERE endpoint = $1 OR session_hash = $2", d.Endpoint, session.Hash); err != nil {
			return err
		}
		var others int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM push_devices d JOIN sessions s ON s.token_hash = d.session_hash
			WHERE s.account_id = $1 AND s.expires_at > now()`, u.AccountID).Scan(&others); err != nil {
			return err
		}
		if others >= mostDevices {
			return httpapi.Fail(http.StatusConflict, "An account can have at most 10 devices. Remove one first.")
		}
		// The session may be ending.
		tag, err := tx.Exec(ctx, `INSERT INTO push_devices (session_hash, endpoint, public_key, secret, name)
			SELECT token_hash, $3, $4, $5, $6 FROM sessions WHERE token_hash = $2 AND account_id = $1 AND expires_at > now() FOR KEY SHARE
			ON CONFLICT DO NOTHING`, u.AccountID, session.Hash, d.Endpoint, d.PublicKey, d.Secret, name)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpapi.Fail(http.StatusConflict, "The session or the subscription has just changed. Try again.")
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s service) removeDevice(w http.ResponseWriter, r *http.Request, u auth.User, _ auth.Session) error {
	missing := httpapi.Fail(http.StatusNotFound, "The device was not found.")
	id, ok := positive(r.PathValue("id"))
	if !ok {
		return missing
	}
	tag, err := s.DB.Exec(r.Context(), `DELETE FROM push_devices d USING sessions s
		WHERE d.id = $2 AND s.token_hash = d.session_hash AND s.account_id = $1`, u.AccountID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return missing
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

var adminsOnly = httpapi.Fail(http.StatusForbidden, "Only server administrators can manage alerts for this server.")

func (s service) getDeviceSettings(w http.ResponseWriter, r *http.Request, u auth.User, _ auth.Session) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	var out api.DeviceSettings
	if err := s.DB.QueryRow(r.Context(), "SELECT enabled FROM push_settings").Scan(&out.Enabled); err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s service) setDeviceSettings(w http.ResponseWriter, r *http.Request, u auth.User, _ auth.Session) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	in, err := httpapi.Read[struct {
		Enabled *bool `json:"enabled"`
	}](w, r)
	if err != nil {
		return err
	}
	if in.Enabled == nil {
		return httpapi.Invalid(map[string]string{"enabled": "Send true or false."})
	}
	if err := s.turnAlerts(r.Context(), u.AccountID, *in.Enabled); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s service) turnAlerts(ctx context.Context, account string, on bool) error {
	key, err := push.NewKey()
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, account, "api"); err != nil {
			return err
		}
		// Whoever loses the rights at this moment is either refused or was first.
		var admin bool
		err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", account).Scan(&admin)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !access.Administer.Allows(admin, nil) {
			return adminsOnly
		}
		// The first key stays, because every device depends on it.
		if _, err := tx.Exec(ctx, "UPDATE push_settings SET enabled = $1, private_key = coalesce(private_key, $2)", on, key); err != nil {
			return err
		}
		if !on {
			_, err = tx.Exec(ctx, "DELETE FROM push_queue")
			return err
		}
		return nil
	})
}
