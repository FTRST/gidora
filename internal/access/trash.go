package access

import (
	"context"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/httpapi"
)

// InTrash refuses to remove something that projects in the trash still use,
// because nobody could tell afterwards what they had. using is a condition on
// projects p. The answer names hidden projects, so only call it for a server
// administrator.
func InTrash(ctx context.Context, tx pgx.Tx, using string, args ...any) error {
	var keys []string
	err := tx.QueryRow(ctx, `SELECT coalesce(array_agg(p.key ORDER BY p.key, p.id), '{}') FROM projects p
		WHERE p.deleted_at IS NOT NULL AND (`+using+`)`, args...).Scan(&keys)
	if err != nil || len(keys) == 0 {
		return err
	}
	list := strings.Join(keys, ", ")
	return &httpapi.Error{
		Status:  http.StatusConflict,
		Message: "First restore these projects from the trash, or delete them for good: " + list + ".",
		Fields:  map[string]string{"trash": list},
	}
}
