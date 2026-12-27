package workflows

import (
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
)

func (c *catalog) snapshot(id string) error {
	_, err := c.tx.Exec(c.ctx, "SELECT snapshot_workflow($1)", id)
	return err
}

func (c *catalog) publishGraphs(create bool) (any, error) {
	out, err := c.save(create)
	if err != nil {
		return nil, err
	}
	for _, flow := range *out.Workflows {
		if err := c.snapshot(*flow.Id); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c *catalog) history(list bool) (any, error) {
	in, err := decode[api.WorkflowHistoryReadRequest](c.body)
	if err != nil {
		return nil, err
	}
	id := value(in.WorkflowId)
	if id == "" || !list && value(in.Version) < 1 {
		return nil, bad("Supply a workflow ID and a version to read.")
	}
	if c.find(id) == nil {
		return nil, pgx.ErrNoRows
	}
	const from = " FROM workflow_history WHERE workflow_id=$1 AND written_at>=now()-interval '365 days'"
	if !list {
		var out api.WorkflowHistoryReadResponseDTO
		err := c.tx.QueryRow(c.ctx, "SELECT document"+from+" AND version=$2", id, *in.Version).Scan(&out)
		return out, err
	}
	rows, err := c.tx.Query(c.ctx, "SELECT version,written_at"+from+" ORDER BY version DESC", id)
	if err != nil {
		return nil, err
	}
	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.WorkflowHistoryItemDTO, error) {
		var version int64
		var at time.Time
		err := row.Scan(&version, &at)
		return api.WorkflowHistoryItemDTO{WorkflowId: &id, WorkflowVersion: &version, WrittenAt: new(at.UTC().Format(time.RFC3339Nano)), IsIntermediate: new(false)}, err
	})
	return api.WorkflowHistoryListResponseDTO{Entries: &entries}, err
}
