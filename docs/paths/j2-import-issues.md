# J2: Import projects and issues

Issue: [#127](https://github.com/occupysaas/gidora/issues/127), part of [#39](https://github.com/occupysaas/gidora/issues/39)

- **Track:** J, Jira import
- **Size:** Large
- **Needs:** [J1](j1-jira-check.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Projects, people, statuses and workflows, issues with their numbers, comments and history, as the design says.
- Restricted issues get a security level. Restricted comments stay out.
- Stopping at any point and running it again gives the same result as one run.

## Out of scope

- Custom fields, sprints, files and watchers (J3, J4).
- Updating a project that was imported before.

## Code areas

- `internal/jira`
- migrations

## Decisions needed

The [design for the whole area](../designs/jira-import.md) settles the rest.

- How to choose between statuses with the same name and different categories.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/j2-import-issues.md`.
3. Work on a branch named `j2-import-issues`. The pull request says `Closes #127`.
