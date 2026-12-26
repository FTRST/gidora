# S10: Workflow diagram and drafts

Issue: [#137](https://github.com/occupysaas/gidora/issues/137), left open by [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Large
- **Needs:** [S6](s6-workflow-names.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A picture of a workflow that also works as a list, by keyboard and with a screen reader.
- Prepare changes to a workflow in use as a draft, then publish them at once.

## Out of scope

- Drawing workflows by hand on a canvas.

## Code areas

- `web/src/workflows`
- `internal/workflows`

## Decisions needed

- Whether a layout can be computed well enough without a new dependency.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s10-workflow-diagram.md`.
3. Work on a branch named `s10-workflow-diagram`. The pull request says `Closes #137`.
