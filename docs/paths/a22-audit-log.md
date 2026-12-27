# A22: Log of administrative changes, and server settings

Issue: [#231](https://github.com/occupysaas/gidora/issues/231), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Record who changed permissions, members, groups, workflows, fields, sign-in and projects, and when. Nobody can change the log.
- Server administrators can search it.
- A notice for everyone at the top of the app, and the documented server settings that fit Gidora.

## Out of scope

- Logging who read what.

## Code areas

- `internal/audit`, new
- `internal/auth`, `internal/projects`
- `web/src/people`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getBanner`, `setBanner`, `getApplicationProperty`, `getAdvancedSettings`, `setApplicationProperty`

## Decisions needed

- How long entries stay, and which personal data they contain.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a22-audit-log.md`.
3. Work on a branch named `a22-audit-log`. The pull request says `Closes #231`.
