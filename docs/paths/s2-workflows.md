# S2: Workflows and transitions in the server

Issue: [#69](https://github.com/occupysaas/gidora/issues/69), part of [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Large
- **Needs:** [S1](s1-statuses-in-database.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A workflow is a set of statuses and the moves allowed between them. Each project uses one.
- Listing and making transitions follows the project's workflow. Projects start with today's, where every move is allowed.
- The documented operations to create, read, change and delete statuses and workflows.
- What happens to issues whose status goes away: someone chooses a new one first.

## Out of scope

- The editor (S3).
- Conditions on moves (S5).

## Code areas

- `internal/workflows`, `internal/issues/transitions.go`
- `api/operations.json`
- migrations

## Decisions needed

- Whether issue types in a project can have different workflows.
- Whether a change applies at once or starts as a draft.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s2-workflows.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `s2-workflows`. The pull request says `Closes #69`.
