package issues

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/fields"
)

// ReplaceChoice updates locked issues in one transaction. A multi-select may
// already have the new choice. Keep its first occurrence after replacement.
func ReplaceChoice(ctx context.Context, tx pgx.Tx, u auth.User, ids []int64, key string, contextID int64, old, next string) error {
	all, err := fields.List(ctx, tx, []string{key})
	if err != nil {
		return err
	}
	if len(all) != 1 {
		return pgx.ErrNoRows
	}
	options, err := fields.Options(ctx, tx, []int64{contextID})
	if err != nil {
		return err
	}
	var replacement value
	found := false
	for _, o := range options[contextID] {
		if o.Id == old {
			found = true
		}
		if o.Id == next && !o.Disabled {
			replacement = value{Option: &next, Label: o.Value}
		}
	}
	if !found || next != "" && replacement.Option == nil {
		return pgx.ErrNoRows
	}
	fieldID := all[0].ID
	before, err := readValues(ctx, tx, u.AccountID, ids, []int64{fieldID})
	if err != nil {
		return err
	}
	for _, id := range ids {
		var after []value
		seen := false
		for _, v := range before[id][fieldID] {
			if v.Option == nil {
				return pgx.ErrNoRows
			}
			if *v.Option == old {
				if next == "" {
					continue
				}
				v = replacement
			}
			if *v.Option == next {
				if seen {
					continue
				}
				seen = true
			}
			after = append(after, v)
		}
		changes, err := (issue{id: id}).saveCustom(ctx, tx, u, customChange{fields: all, old: before[id], next: values{fieldID: after}})
		if err != nil {
			return err
		}
		if err = Touch(ctx, tx, u, []int64{id}, changes...); err != nil {
			return err
		}
	}
	return nil
}
