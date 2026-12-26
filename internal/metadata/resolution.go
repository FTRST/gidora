package metadata

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
)

// Resolution says how a finished issue ended. Exactly one is the default.
type Resolution struct {
	Entry
	Default bool
}

// ReadResolutions returns every resolution, in the order people see them.
func ReadResolutions(ctx context.Context, db Querier) ([]Resolution, error) {
	rows, err := db.Query(ctx, "SELECT id, name, description, is_default FROM resolutions ORDER BY position, id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (r Resolution, err error) {
		err = row.Scan(&r.ID, &r.Name, &r.Description, &r.Default)
		return r, err
	})
}

// LockResolutions keeps the list as it returns it, or for a change, keeps
// everyone else away from it. Take this lock after all others.
func LockResolutions(ctx context.Context, tx pgx.Tx, change bool) ([]Resolution, error) {
	lock := "pg_advisory_xact_lock_shared"
	if change {
		lock = "pg_advisory_xact_lock"
	}
	if _, err := tx.Exec(ctx, "SELECT "+lock+"(hashtext('resolutions'))"); err != nil {
		return nil, err
	}
	return ReadResolutions(ctx, tx)
}

// FindResolution returns the resolution with this ID, or if id is empty, with this name.
func FindResolution(all []Resolution, id, name string) (Resolution, bool) {
	for _, r := range all {
		if id != "" && strconv.Itoa(r.ID) == id || id == "" && strings.EqualFold(r.Name, name) {
			return r, true
		}
	}
	return Resolution{}, false
}

// DefaultResolution returns what a finished issue gets when nobody chose one.
func DefaultResolution(all []Resolution) Resolution {
	for _, r := range all {
		if r.Default {
			return r
		}
	}
	panic("no default resolution")
}

// ResolutionAPI returns a resolution in the API's format, or nil if e has no ID.
func ResolutionAPI(e Entry, origin string) *api.Resolution {
	if e.ID == 0 {
		return nil
	}
	return &api.Resolution{Self: ptr(resolutionLink(origin, e)), Id: ptr(strconv.Itoa(e.ID)), Name: &e.Name, Description: &e.Description}
}

func resolutionLink(origin string, e Entry) string {
	return fmt.Sprintf("%s/rest/api/3/resolution/%d", origin, e.ID)
}
