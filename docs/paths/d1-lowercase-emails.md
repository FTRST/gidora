# D1: Store email addresses in lower case

Issue: [#294](https://github.com/occupysaas/gidora/issues/294), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** D, Database
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Every address is stored in lower case, wherever it comes from: the app, the API, sign-in providers, imports and the command line.
- Use the PostgreSQL extension citext if the database has it. Without it, everything works the same.
- Existing addresses are changed by a migration, which stops with a clear message if two accounts differ only in case.

## Out of scope

- Confirming that an address belongs to someone.

## Code areas

- `internal/store`
- `internal/auth`
- `internal/people`

## Decisions needed

- How one schema works both with and without the extension, also after restoring a backup elsewhere.
- What the migration does if two accounts have the same address.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/d1-lowercase-emails.md`.
3. Work on a branch named `d1-lowercase-emails`. The pull request says `Closes #294`.
