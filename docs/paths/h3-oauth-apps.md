# H3: Let other programs act for someone (OAuth 2.0)

Issue: [#210](https://github.com/occupysaas/gidora/issues/210), part of [#40](https://github.com/occupysaas/gidora/issues/40)

- **Track:** H, Webhooks and apps
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Administrators register a program. A person agrees to what it may do, and can take that back.
- The authorization code flow with PKCE (RFC 6749, RFC 7636), with short tokens that can be renewed.
- A program never gets more than the person has, and only what it asked for.

## Out of scope

- Being a sign-in provider for other apps.

## Code areas

- `internal/auth`
- `web/src/account`

## Decisions needed

- Which scopes there are, and how they match the documented ones.
- Whether passwords, tokens and administration stay closed to programs.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/h3-oauth-apps.md`.
3. Work on a branch named `h3-oauth-apps`. The pull request says `Closes #210`.
