# S3: Workflow editor

Issue: [#70](https://github.com/occupysaas/gidora/issues/70), part of [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Large
- **Needs:** [S2](s2-workflows.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A page where administrators add, rename, order and remove statuses, and choose the allowed moves.
- It works fully by keyboard, on a phone and with a screen reader. A diagram, if there is one, is an addition to that.
- Before removing a status that issues use, it asks where they should go.

## Out of scope

- Conditions on moves (S5).

## Code areas

- `web/src/workflows`

## Decisions needed

- A list, a table or a diagram as the main view.
- How several projects share a workflow.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s3-workflow-editor.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `s3-workflow-editor`. The pull request says `Closes #70`.
