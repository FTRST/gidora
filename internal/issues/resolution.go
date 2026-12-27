package issues

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

const badResolution = "Choose a resolution."

// reference names a choice by ID or by name.
type reference struct{ id, name string }

// readReference reads {"id": "1"} or {"name": "Done"}.
func readReference(value json.RawMessage) (reference, bool) {
	var ref struct {
		ID   json.RawMessage `json:"id"`
		Name string          `json:"name"`
	}
	err := json.Unmarshal(value, &ref)
	return reference{strings.Trim(string(ref.ID), `"`), ref.Name}, err == nil
}

// settleResolution makes the resolution follow the status: a finished issue has
// the chosen one, its earlier one or the default, and others have none.
func (i *issue) settleResolution(ctx context.Context, tx pgx.Tx) error {
	if i.status.Category != metadata.Finished {
		i.resolution = metadata.Entry{}
		if i.chosen != nil {
			return httpapi.Invalid(map[string]string{"resolution": "This move does not finish the issue, so it takes no resolution."})
		}
		return nil
	}
	if i.chosen == nil && i.resolution.ID != 0 {
		return nil
	}
	all, err := metadata.LockResolutions(ctx, tx, false)
	if err != nil {
		return err
	}
	next := metadata.DefaultResolution(all)
	if i.chosen != nil {
		var known bool
		if next, known = metadata.FindResolution(all, i.chosen.id, i.chosen.name); !known {
			return httpapi.Invalid(map[string]string{"resolution": badResolution})
		}
	}
	i.resolution = next.Entry
	return nil
}

// saveResolution stores the resolution of an issue that this transaction has locked.
func (i issue) saveResolution(ctx context.Context, tx pgx.Tx) (err error) {
	if i.resolution.ID == 0 {
		_, err = tx.Exec(ctx, "DELETE FROM issue_resolutions WHERE issue_id = $1", i.id)
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO issue_resolutions (issue_id, resolution_id) VALUES ($1, $2)
			ON CONFLICT (issue_id) DO UPDATE SET resolution_id = excluded.resolution_id`, i.id, i.resolution.ID)
	}
	return err
}

// SettleResolutions does the same for all issues i that fit which, after their
// status or its category changed. Lock their projects first. $3 in which is arg.
func SettleResolutions(ctx context.Context, tx pgx.Tx, u auth.User, which string, arg any) error {
	if err := access.Upkeep(ctx, tx); err != nil {
		return err
	}
	all, err := metadata.LockResolutions(ctx, tx, false)
	if err != nil {
		return err
	}
	fallback := metadata.DefaultResolution(all)
	rows, err := tx.Query(ctx, `WITH wrong AS (
			SELECT i.id, st.category = 'done' AS finished FROM issues i JOIN statuses st ON st.id = i.status_id
			WHERE `+access.VisibleIssue("i", "$1")+` AND (`+which+`)
				AND (st.category = 'done') <> EXISTS (SELECT 1 FROM issue_resolutions r WHERE r.issue_id = i.id)),
		added AS (INSERT INTO issue_resolutions (issue_id, resolution_id) SELECT id, $2::integer FROM wrong WHERE finished RETURNING issue_id),
		removed AS (DELETE FROM issue_resolutions WHERE issue_id IN (SELECT id FROM wrong WHERE NOT finished) RETURNING issue_id, resolution_id)
		SELECT issue_id, 0 FROM added UNION ALL SELECT * FROM removed ORDER BY 1`, u.AccountID, fallback.ID, arg)
	if err != nil {
		return err
	}
	// The issues by the resolution they lost, or 0 for those that got one.
	groups := map[int][]int64{}
	var id int64
	var lost int
	if _, err := pgx.ForEachRow(rows, []any{&id, &lost}, func() error { groups[lost] = append(groups[lost], id); return nil }); err != nil {
		return err
	}
	for lost, ids := range groups {
		change := ResolutionChange(metadata.Entry{}, fallback.Entry)
		if lost != 0 {
			before, _ := metadata.FindResolution(all, strconv.Itoa(lost), "")
			change = ResolutionChange(before.Entry, metadata.Entry{})
		}
		if err := Touch(ctx, tx, u, ids, change); err != nil {
			return err
		}
	}
	return nil
}

// ResolutionChange is the entry in an issue's history. No ID means none.
func ResolutionChange(from, to metadata.Entry) Change {
	id := func(e metadata.Entry) string {
		if e.ID == 0 {
			return ""
		}
		return strconv.Itoa(e.ID)
	}
	return Change{Field: "resolution", From: id(from), FromText: from.Name, To: id(to), ToText: to.Name}
}

// Touch marks issues as updated and records why.
func Touch(ctx context.Context, tx pgx.Tx, u auth.User, ids []int64, changes ...Change) error {
	if _, err := tx.Exec(ctx, "UPDATE issues SET updated_at = clock_timestamp() WHERE id = ANY($1) AND "+access.VisibleIssue("issues", "$2"), ids, u.AccountID); err != nil {
		return err
	}
	_, err := RecordAll(ctx, tx, ids, u, changes...)
	return err
}
