# S12: Several boards for a project

Issue: [#139](https://github.com/occupysaas/gidora/issues/139), left open by [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Large
- **Needs:** [S11](s11-column-limits.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Create, name and delete boards, each with its own columns and a JQL filter.
- The documented operations to create and delete a board.

## Out of scope

- Boards over several projects.

## Code areas

- `internal/boards`
- `web/src/boards`
- migrations

## Decisions needed

- Which board has the sprints and the backlog.
- What the address of a board looks like, so that old links keep working.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s12-several-boards.md`.
3. Work on a branch named `s12-several-boards`. The pull request says `Closes #139`.
