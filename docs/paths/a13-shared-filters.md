# A13: Share saved filters

Issue: [#200](https://github.com/occupysaas/gidora/issues/200), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Share a filter with a project, role, group or everyone signed in.
- Someone else's filter shows only what its reader can see.
- Give a filter to someone else, and choose the usual columns of results.

## Out of scope

- Filters without signing in.

## Code areas

- `internal/filters`
- `web/src/search`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getDefaultShareScope`, `setDefaultShareScope`, `changeFilterOwner`, `getSharePermissions`, `addSharePermission`, `deleteSharePermission`, `getSharePermission`, `getIssueNavigatorDefaultColumns`, `setIssueNavigatorDefaultColumns`

## Decisions needed

- Who may share with everyone.
- What a shared filter reveals through the names in its JQL.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a13-shared-filters.md`.
3. Work on a branch named `a13-shared-filters`. The pull request says `Closes #200`.
