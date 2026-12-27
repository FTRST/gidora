# A17: Archive issues and projects

Issue: [#225](https://github.com/occupysaas/gidora/issues/225), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Archive a project or single issues, and bring them back. Archived ones are read-only and out of lists, boards and searches.
- Links to them keep working for people who could see them before.

## Out of scope

- Deleting old issues by themselves.

## Code areas

- `internal/projects`, `internal/issues`, `internal/access`
- `web/src/projects`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`archiveIssuesAsync`, `archiveIssues`, `unarchiveIssues`, `exportArchivedIssues`, `archiveProject`, `deleteProjectAsynchronously`

## Decisions needed

- Who may archive, and what happens to an active sprint.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a17-archive.md`.
3. Work on a branch named `a17-archive`. The pull request says `Closes #225`.
