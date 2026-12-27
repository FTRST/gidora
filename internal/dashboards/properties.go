package dashboards

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
)

var noProperty = httpapi.Fail(404, "Property not found.")

func (s service) property(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	item, key := number(r.PathValue("itemId")), r.PathValue("propertyKey")
	var value json.RawMessage
	var readErr error
	if r.Method == "PUT" {
		value, readErr = httpapi.Read[json.RawMessage](w, r)
	}
	status := 200
	var out any
	err := s.with(r, u, r.Method == "PUT" || r.Method == "DELETE", func(tx pgx.Tx, id int64) error {
		var found bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM dashboard_gadgets WHERE dashboard_id = $1 AND id = $2)", id, item).Scan(&found); err != nil {
			return err
		}
		if !found {
			return noGadget
		}
		if readErr != nil {
			return readErr
		}
		if key == "" {
			rows, err := tx.Query(ctx, "SELECT key FROM dashboard_properties WHERE gadget_id = $1 ORDER BY key", item)
			if err != nil {
				return err
			}
			keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return err
			}
			list := []api.PropertyKey{}
			for _, k := range keys {
				list = append(list, api.PropertyKey{Key: &k, Self: new(s.Origin(r) + r.URL.EscapedPath() + "/" + url.PathEscape(k))})
			}
			out = api.PropertyKeys{Keys: &list}
			return nil
		}
		if len(key) > 255 || strings.TrimSpace(key) == "" || key == "." || key == ".." || strings.ContainsAny(key, "/\x00") {
			return invalid("propertyKey", "Give a key of up to 255 bytes without slashes.")
		}
		switch r.Method {
		case "GET", "HEAD":
			err := tx.QueryRow(ctx, "SELECT value FROM dashboard_properties WHERE gadget_id = $1 AND key = $2", item, key).Scan(&value)
			if errors.Is(err, pgx.ErrNoRows) {
				return noProperty
			}
			if err != nil {
				return err
			}
		case "DELETE":
			tag, err := tx.Exec(ctx, "DELETE FROM dashboard_properties WHERE gadget_id = $1 AND key = $2", item, key)
			if err == nil && tag.RowsAffected() == 0 {
				return noProperty
			}
			status = 204
			return err
		case "PUT":
			if len(value) > 32768 {
				return invalid("value", "Use up to 32768 bytes of JSON.")
			}
			tag, err := tx.Exec(ctx, "UPDATE dashboard_properties SET value = $3 WHERE gadget_id = $1 AND key = $2", item, key, value)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				var count int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM dashboard_properties WHERE gadget_id = $1", item).Scan(&count); err != nil {
					return err
				}
				if count >= 32 {
					return invalid("propertyKey", "A gadget can have at most 32 properties.")
				}
				status = 201
				if _, err := tx.Exec(ctx, "INSERT INTO dashboard_properties VALUES($1, $2, $3)", item, key, value); err != nil {
					return err
				}
			}
		}
		out = api.EntityProperty{Key: &key, Value: value}
		return nil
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
