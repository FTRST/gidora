# L1: Sign in with OpenID Connect in the server

Issue: [#90](https://github.com/occupysaas/gidora/issues/90), part of [#42](https://github.com/occupysaas/gidora/issues/42)

- **Track:** L, Single sign-on
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Settings for one identity provider: address, client ID and secret. It works with any provider that follows OpenID Connect, such as zeroauthy or Keycloak.
- Send people to the provider and check its answer: state, nonce, PKCE, signature, issuer, audience and expiry.
- Link an account to the provider's permanent user ID, never to an email address alone. An address that the provider hasn't verified never links to an account.
- Sessions, roles and API tokens stay as they are.

## Out of scope

- Creating accounts (L4).
- SAML and SCIM.

## Code areas

- `internal/auth`, `cmd/gidora`
- `api/overlay.json`
- migrations

## Decisions needed

- How an existing account is linked the first time. Suggestion: by verified email address, once.
- Whether to support more than one provider.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l1-openid-sign-in.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `l1-openid-sign-in`. The pull request says `Closes #90`.
