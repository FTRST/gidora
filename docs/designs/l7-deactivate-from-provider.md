# L7 – Create and deactivate accounts from the provider

Issue [#155](https://github.com/occupysaas/gidora/issues/155) · [Plan](../superpowers/plans/2026-12-26-scim.md)

## Why

Someone who leaves the organization keeps their sessions and API tokens until an
administrator thinks of it. Groups only change when people sign in. The provider knows
both at once, and SCIM 2.0 (RFC 7643 and RFC 7644) is the standard way to say so.

## Decisions

**One address, our own.** `/rest/gidora/1/scim/v2` has `Users`, `Groups`,
`ServiceProviderConfig`, `ResourceTypes` and `Schemas`. It is under `/rest/` because
proxies already send that to the server. It isn't in `api/openapi.json`: the standard
describes it, and `Schemas` says which attributes there are.

**What providers send.** POST, PUT, PATCH and DELETE. PATCH takes `add`, `replace` and
`remove` in any case, with a path, with a filter in the path, or without a path, and
`active` also as a text. Filters are `eq`, joined with `and`. An attribute that Gidora doesn't have, such as a
phone number, is ignored, because refusing it would stop everything else in the request.
Bulk, sorting, passwords and ETags aren't supported, and `ServiceProviderConfig` says so.
A user can have 128 KiB and a group 4 MiB in one request.

**One token for each provider**, made by a server administrator with a session, shown
once and stored as a hash. It opens only these addresses, and nothing else opens them.
Every failure gives the same 401. **It doesn't expire**: when an expired token stops
working, nobody is deactivated any more, and nobody notices. The page shows when the
provider last called instead. A new token replaces the old one at once, or after 24 hours
so that there is time to enter it. A write checks the token again after waiting for its turn.

**A provider manages an account that it created, or that it matched by address when
creating.** Only one provider manages an account. It sees and changes no other. The
rules for matching are those of [L6](l6-several-providers.md):

- An account with a password or administrator rights only goes to `main`.
- An account with a link to another provider goes to nobody, except to `main` if it has a
  link there too.
- An account that an administrator deactivated goes to nobody.
- An address in a listed domain can only be used by the providers named there. This also
  holds when an address changes. Other domains need no entry, unlike at sign-in: making the
  token was the permission.

Everything else that is in the way gives the same 409, so a provider learns only that an
address is in use, which the standard makes unavoidable. The log has the reason and the
account's ID.

**The first sign-in works as before**, by a verified address at the provider. SCIM's
`externalId` is whatever the provider chose. Taking it for the subject of an ID token
could open the account to someone else. New: an account that a provider manages
is linked by address only through that provider.

**`active: false` and DELETE deactivate**, with the code that People uses: sessions (and
with them unfinished links), API tokens and password links end in the same transaction.
Nothing that the person wrote changes. After DELETE the provider gets 404, as the standard
asks. If it creates the person again with the same address and `externalId`, the account
comes back. With another `externalId` it is refused, because the address may have a new owner.

**Both the provider and an administrator can keep someone out, and each only takes back
their own.** Gidora stores what the provider said last apart from what an administrator
did. An administrator can deactivate a managed account at any time, and the provider can't
undo that. People doesn't reactivate someone whom the provider deactivated. To do so
anyway, an administrator first chooses to manage the account in Gidora, which ends the provider's
part in it, and then reactivates it. These are two steps so that it can't happen by accident.

**The last active administrator who can sign in stays.** Deactivating or deleting them, or
taking the rights away through a group, is refused as a whole with 400 `mutability`. So is
changing their address if they only have a password, since they sign in with the address.
At sign-in the rights are kept silently (L5), but here there is someone to tell.

**Names and addresses follow the provider.** The address is the primary one of `emails`,
else the one for work, else the first, else `userName`. An open password link
ends when the address changes, because it may have been sent to the old one.

**Groups: the mapping stays, and what feeds it is a choice.** The settings say if the
deciding provider's groups come from its sign-ins or from SCIM, never from both. SCIM groups of
any provider are stored under their names, but only count if that provider decides,
SCIM is chosen and the name is mapped. Then:

- A mapped group has exactly the members that the provider's groups give it, at once.
  Others lose their place, because nobody could remove them by hand.
- Nothing changes until the provider has sent a group with that name, nor when it creates
  an empty one: many create a group first and add people afterwards. So it's best to
  let the provider send its groups first, and then to choose SCIM.
- Groups for administrators do the same with the accounts that the provider manages. An
  administrator whom it doesn't manage keeps the rights.
- Built-in groups can't be mapped, as before. A provider can't see or touch groups here.

All members of a change are saved with a few statements, however many there are. Sessions
still end after 12 hours: if the provider can't reach Gidora, a new sign-in is the only
sign that the person is still there.

**Removing the token or the provider changes no account and no group.** The administrator can take over
one account in People, or all of a provider's when removing the token.

**Every change takes the lock for account administration first**, like sign-ins and
People. Requests from a provider therefore run one after the other. Two that
create the same person make one account, and the second gets 409.

**The page shows the last call and the last problem** as one of five fixed reasons, without
names or addresses.

## What changes

- Tables `scim_access`, `scim_users`, `scim_groups` and `scim_group_members`, and
  `groups_source` in the settings.
- `GET /rest/gidora/1/provisioning`, `POST …/{providerId}/token`, `DELETE …/{providerId}`, and
  `DELETE /rest/gidora/1/people/{accountId}/provider`.
- `listPeople` says who manages an account and whether the provider deactivated it.
  `changeAccount` answers 409 when reactivating such an account.
- The sign-in settings page has the tokens and the choice for groups.

## Tests

Tokens, matching and takeover, every form of PATCH, deactivating, the last administrator,
groups with 10,000 members, filters, paging, bad input and two requests at once, against
PostgreSQL. In the browser: the token, a managed person, and three languages at 320 pixels.

## Left for later

Offering the provider's group names in the settings. Groups inside groups. Trying it with a
real provider: so far only these tests speak SCIM to Gidora.
