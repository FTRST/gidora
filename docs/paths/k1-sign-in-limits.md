# K1: Slow down repeated sign-in attempts

Issue: [#303](https://github.com/occupysaas/gidora/issues/303), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** K, Security
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Limit attempts for an account and for an address on the network: signing in, tokens, links to set a password and OAuth.
- Nobody can lock someone else out for long.
- Administrators see such attempts in the log.

## Out of scope

- A second factor. Sign-in providers have it.

## Code areas

- `internal/auth`

## Decisions needed

- Where the counts are kept when several servers share a database.
- How the server learns the real address behind a proxy.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/k1-sign-in-limits.md`.
3. Work on a branch named `k1-sign-in-limits`. The pull request says `Closes #303`.
