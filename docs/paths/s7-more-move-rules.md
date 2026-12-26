# S7: More rules for who can make a move

Issue: [#134](https://github.com/occupysaas/gidora/issues/134), left open by [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Limit a move to single people, groups or a permission, besides roles, assignee and reporter.
- Combine several conditions, where all or any of them must be true.
- The issue page can say which moves someone can't make, and why.

## Out of scope

- Conditions on field values.

## Code areas

- `internal/workflows`, `internal/issues`
- `web/src/workflows`

## Decisions needed

- How much the reason may reveal about roles and groups.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s7-more-move-rules.md`.
3. Work on a branch named `s7-more-move-rules`. The pull request says `Closes #134`.
