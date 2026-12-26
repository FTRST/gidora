# L4: New accounts and required single sign-on

Issue: [#93](https://github.com/occupysaas/gidora/issues/93), part of [#42](https://github.com/occupysaas/gidora/issues/42)

- **Track:** L, Single sign-on
- **Size:** Medium
- **Needs:** [L2](l2-openid-pages.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Administrators can let the provider's people get an account when they first sign in. This is off at first.
- Administrators can turn passwords off for everyone. This needs a working sign-in through the provider first, and there is a way back in from the command line.

## Out of scope

- Removing accounts when someone leaves (SCIM).

## Code areas

- `internal/auth`, `cmd/gidora`
- `web/src/people`

## Decisions needed

- Who may get an account: everyone at the provider, or by email domain or group.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l4-openid-accounts.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `l4-openid-accounts`. The pull request says `Closes #93`.
