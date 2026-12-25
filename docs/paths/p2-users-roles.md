# P2: Users and roles

Issue: [#21](https://github.com/occupysaas/gidora/issues/21)

- **Track:** P, Projects and people
- **Size:** Medium
- **Needs:** [P1](p1-project-pages.md), [A2](a2-users-groups-api.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Pages to add and deactivate users.
- A small set of project roles that decide who can view, edit and administer a project, enforced by the server.

## Out of scope

- Full permission schemes.

## Code areas

- `internal/access`
- `web/src/people`
- migrations

## Decisions needed

- Which roles 0.1.0 has.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p2-users-roles.md`.
3. Work on a branch named `p2-users-roles`. The pull request says `Closes #21`.
