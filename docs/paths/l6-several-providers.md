# L6: Several sign-in providers

Issue: [#154](https://github.com/occupysaas/gidora/issues/154), left open by [#42](https://github.com/occupysaas/gidora/issues/42)

- **Track:** L, Single sign-on
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Use more than one OpenID Connect provider on a server.
- An account can be linked to several. Existing links keep working.

## Out of scope

- SAML.

## Code areas

- `internal/auth`, `cmd/gidora`
- `web/src/people`, `web/src/account`

## Decisions needed

- How several providers are configured.
- Which provider decides about groups and administrators.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l6-several-providers.md`.
3. Work on a branch named `l6-several-providers`. The pull request says `Closes #154`.
