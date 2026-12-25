# A1: Fields, priorities and statuses API

Issue: [#19](https://github.com/occupysaas/gidora/issues/19)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** [C4](c4-issue-core.md)
- **Notes:** independent

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Documented read endpoints for fields, issue types, priorities, resolutions and statuses.
- The metadata that clients need to create and edit issues.

## Out of scope

- Changing this configuration.

## Code areas

- `internal/metadata`

## Decisions needed

- Which optional response fields to leave out at first.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a1-metadata-api.md`.
3. Work on a branch named `a1-metadata-api`. The pull request says `Closes #19`.
