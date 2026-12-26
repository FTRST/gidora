# L2: Sign-in button and linked accounts

Issue: [#91](https://github.com/occupysaas/gidora/issues/91), part of [#42](https://github.com/occupysaas/gidora/issues/42)

- **Track:** L, Single sign-on
- **Size:** Small
- **Needs:** [L1](l1-openid-sign-in.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The sign-in page offers the provider under a name that the administrator sets.
- Every way it can fail has a clear message in all languages, such as no account or an address that isn't verified.
- The account page shows the link and can remove it, but never the last way to sign in.

## Out of scope

- Turning passwords off (L4).

## Code areas

- `web/src/pages/SignInPage.vue`, `web/src/account`

## Decisions needed

- Whether an administrator can remove someone's link.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l2-openid-pages.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `l2-openid-pages`. The pull request says `Closes #91`.
