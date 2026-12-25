# A2: Users and groups API

Issue: [#20](https://github.com/occupysaas/gidora/issues/20)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** [C4](c4-issue-core.md)
- **Notes:** independent

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Documented endpoints for the current user, user search, assignable users and groups.

## Out of scope

- User pages and roles (P2).

## Code areas

- `internal/users`

## Decisions needed

- Which personal details the API shows, and to whom.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a2-users-groups-api.md`.
3. Work on a branch named `a2-users-groups-api`. The pull request says `Closes #20`.
