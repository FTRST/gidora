# S6: Rename workflows, and safe saves

Issue: [#133](https://github.com/occupysaas/gidora/issues/133), left open by [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Rename a workflow in the editor.
- Two people who save a project's workflow, its board columns or a shared status at the same time: the second one is told, instead of overwriting the first.

## Out of scope

- Drafts (S10).

## Code areas

- `internal/workflows`, `internal/projects`
- `web/src/workflows`, `web/src/boards`

## Decisions needed

- How a rename fits the documented operations, which have no field for it.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s6-workflow-names.md`.
3. Work on a branch named `s6-workflow-names`. The pull request says `Closes #133`.
