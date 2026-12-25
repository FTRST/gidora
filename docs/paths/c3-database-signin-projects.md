# C3: Database, sign-in and projects

Issue: [#3](https://github.com/occupysaas/gidora/issues/3)

- **Track:** C, Core
- **Size:** Large
- **Needs:** [C2](c2-api-contract.md)
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- PostgreSQL storage and forward-only migrations.
- Sign-in with email and password, sessions, and sign-out.
- API tokens with basic authentication, so existing API clients can connect.
- Create, read, edit and list projects through the API.

## Out of scope

- Single sign-on.
- Detailed permissions.

## Code areas

- `internal/store`, `internal/auth`, `internal/projects`

## Decisions needed

- How one server separates sites, if at all, in 0.1.0.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/c3-database-signin-projects.md`.
3. Work on a branch named `c3-database-signin-projects`. The pull request says `Closes #3`.
