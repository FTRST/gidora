# C4: Issue create, read and edit

Issue: [#4](https://github.com/occupysaas/gidora/issues/4)

- **Track:** C, Core
- **Size:** Large
- **Needs:** [C3](c3-database-signin-projects.md)
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Issue storage with keys such as `DEMO-12`, types, priorities, statuses, assignee, labels and dates.
- Create, read, edit and delete through REST v3, with documented status codes and errors.
- Rich text descriptions in the documented document format.

## Out of scope

- Comments (W3).
- Status changes (B2).
- Custom fields.

## Code areas

- `internal/issues`
- migrations

## Decisions needed

- Which parts of the rich text format 0.1.0 accepts.
- The default issue types and statuses.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/c4-issue-core.md`.
3. Work on a branch named `c4-issue-core`. The pull request says `Closes #4`.
