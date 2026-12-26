# P3: Named permissions in the server

Issue: [#72](https://github.com/occupysaas/gidora/issues/72), part of [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Named permissions, such as browse, create, edit, move, comment, delete and administer, replace the fixed role levels in every check.
- The three built-in roles grant the same as today, and a test shows that for each permission.
- The documented operations that list permissions and tell people which ones they have. The pages use them to decide what to show.

## Out of scope

- Changing who has which permission (P4, P6).

## Code areas

- `internal/access`, and its callers in `internal/`
- `web/src/projects/members.ts`

## Decisions needed

- Which documented permissions make sense in Gidora now.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p3-named-permissions.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `p3-named-permissions`. The pull request says `Closes #72`.
