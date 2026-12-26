# L7: Create and deactivate accounts from the provider

Issue: [#155](https://github.com/occupysaas/gidora/issues/155), left open by [#42](https://github.com/occupysaas/gidora/issues/42)

- **Track:** L, Single sign-on
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A provider can add, change and deactivate accounts and groups with SCIM 2.0 (RFC 7643 and RFC 7644).
- Deactivating ends sessions and API tokens at once.
- The last administrator can't be lost that way.

## Out of scope

- Deleting what someone wrote.

## Code areas

- `internal/auth`, `internal/users`
- `web/src/people`

## Decisions needed

- How this and groups at sign-in fit together.
- How the provider's token is made and changed.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l7-deactivate-from-provider.md`.
3. Work on a branch named `l7-deactivate-from-provider`. The pull request says `Closes #155`.
