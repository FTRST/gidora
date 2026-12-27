// Package audit attributes administrative changes to the caller.
package audit

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Record enables the table-specific history writers for this transaction.
// Local settings disappear on rollback or commit, before the pool reuses
// the connection. A worker can stop a webhook during an API request.
func Record(ctx context.Context, tx pgx.Tx, account, origin string) error {
	_, err := tx.Exec(ctx, `SELECT set_config('gidora.actor',$1,true),
 set_config('gidora.actor_name',coalesce((SELECT display_name FROM users WHERE account_id=$1),''),true),
 set_config('gidora.origin',$2,true)`, account, origin)
	return err
}
