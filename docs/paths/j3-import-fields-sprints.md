# J3: Import custom fields and sprints

Issue: [#128](https://github.com/occupysaas/gidora/issues/128), part of [#39](https://github.com/occupysaas/gidora/issues/39)

- **Track:** J, Jira import
- **Size:** Medium
- **Needs:** [J2](j2-import-issues.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Custom fields of the kinds that Gidora has, with their choices, values and history.
- The sprints of a project's Scrum board, and which issues each one had.

## Out of scope

- Kinds of fields that Gidora doesn't have.

## Code areas

- `internal/jira`
- `internal/fields`
- `internal/boards`

## Decisions needed

The [design for the whole area](../designs/jira-import.md) settles the rest.

- When a Jira field is the same as one that Gidora already has.
- What happens with several boards or several active sprints.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/j3-import-fields-sprints.md`.
3. Work on a branch named `j3-import-fields-sprints`. The pull request says `Closes #128`.
