# P13: Speed with large projects

Issue: [#145](https://github.com/occupysaas/gidora/issues/145), left open by [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A repeatable measurement with 100,000 issues, security levels, watchers and many custom fields, run in GitHub Actions.
- Fix what is slow: search, board, backlog, `watcher` in JQL and deleting a status.
- A board with more than 1,000 issues.

## Out of scope

- Load tests with many people at once.

## Code areas

- `internal/search`, `internal/issues`, `internal/access`
- `scripts/`

## Decisions needed

- Which times are good enough.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p13-large-projects.md`.
3. Work on a branch named `p13-large-projects`. The pull request says `Closes #145`.
