# S1: Statuses in the database

Issue: [#68](https://github.com/occupysaas/gidora/issues/68), part of [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Statuses with a name and a category (To Do, In Progress or Done), stored in the database instead of fixed in the code.
- Everything that now depends on one of the three fixed statuses uses the category: the board, the backlog, search, the history, resolutions and the demo.
- The API answers and the pages stay the same. Existing issues keep their status.

## Out of scope

- Changing which moves are allowed (S2).
- Pages to manage statuses (S3).

## Code areas

- `internal/metadata`, `internal/issues`, `internal/boards`, `internal/search`
- `web/src/issues/names.ts`, `web/mock`
- migrations

## Decisions needed

- Whether statuses belong to the whole server or to a project.
- How names that administrators write are shown in other languages.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s1-statuses-in-database.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `s1-statuses-in-database`. The pull request says `Closes #68`.
