# J7: Import parents, links, work logs and votes

Issue: [#289](https://github.com/occupysaas/gidora/issues/289), part of [#39](https://github.com/occupysaas/gidora/issues/39)

- **Track:** J, Jira import
- **Size:** Medium
- **Needs:** [J6](j6-import-check-guide.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Epics and sub-tasks keep their parent, links between issues and web links come over.
- Work logs with their authors and dates, estimates, and votes.
- What has no place here is in the report, such as links to projects that were not imported.

## Out of scope

- Updating a project that was imported before.

## Code areas

- `internal/jira`

## Decisions needed

The [design for the whole area](../designs/jira-import.md) settles the rest.

- What happens to links between two projects that are imported one after the other.
- Which kinds of links are created here, and when.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/j7-import-links.md`.
3. Work on a branch named `j7-import-links`. The pull request says `Closes #289`.
