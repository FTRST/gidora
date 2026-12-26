# J4: Import files and watchers

Issue: [#129](https://github.com/occupysaas/gidora/issues/129), part of [#39](https://github.com/occupysaas/gidora/issues/39)

- **Track:** J, Jira import
- **Size:** Medium
- **Needs:** [J2](j2-import-issues.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Files on issues, with their authors and dates, without keeping whole files in memory.
- Watchers who can see the issue.
- Files that are too large, or that can't be read, are in the report.

## Out of scope

- Pictures inside texts.

## Code areas

- `internal/jira`
- `internal/attachments`

## Decisions needed

The [design for the whole area](../designs/jira-import.md) settles the rest.

- Whether files come with the issues or in a second pass.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/j4-import-files-watchers.md`.
3. Work on a branch named `j4-import-files-watchers`. The pull request says `Closes #129`.
