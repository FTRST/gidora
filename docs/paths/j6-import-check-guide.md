# J6: Try it with a real Jira, and a guide

Issue: [#131](https://github.com/occupysaas/gidora/issues/131), part of [#39](https://github.com/occupysaas/gidora/issues/39)

- **Track:** J, Jira import
- **Size:** Small
- **Needs:** [J3](j3-import-fields-sprints.md), [J4](j4-import-files-watchers.md)
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The maintainer imports made-up projects from their own free Jira account.
- What differs from the public description is recorded in `docs/compat/observations/` and fixed.
- A guide for administrators.

## Out of scope

- Anyone else's site.

## Code areas

- `docs/`
- `internal/jira`

## Decisions needed

The [design for the whole area](../designs/jira-import.md) settles the rest.

- Which made-up projects cover enough.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/j6-import-check-guide.md`.
3. Work on a branch named `j6-import-check-guide`. The pull request says `Closes #131`.
