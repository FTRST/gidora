# L8 – Groups and signing out with more providers

Issue [#156](https://github.com/occupysaas/gidora/issues/156) · [Plan](../superpowers/plans/2026-12-26-provider-groups-signout.md)

## Why

[L5](l5-openid-groups.md) reads groups only from one claim at the top of the ID token.
Some providers put them inside another claim, and some send them only from the userinfo
endpoint. On a shared computer, signing out of Gidora is also not enough: whoever comes
next gets in again without a password, because the provider still knows the last person.

## Decisions

**A dot goes into a claim, and a claim's own name comes first.** The setting stays one
text: `GIDORA_OIDC_GROUPS_CLAIM=realm_access.roles`. At each level the longest name that
exists wins. So `https://example.org/teams` is still the claim with that name, and
`resource_access.my.client.roles` finds a client called `my.client`. A setting that works
today is the name of a claim that exists, so it means what it meant. JSON Pointer
(`/realm_access/roles`) has no such doubt, but a URL then needs `~1` for each slash, and
hardly any provider's guide writes claims that way.

**A claim that is `null` counts as missing**, because the standard says that a provider
leaves out what it doesn't return.

**The userinfo endpoint is only asked if the ID token doesn't have the claim.** The token
is signed, and asking costs time and can fail. Nor is it asked if the answer wouldn't
matter: nothing is mapped, another provider decides, or groups come from SCIM. A claim that
is there but can't be used doesn't lead to a question either. That is a mistake to fix, not
a gap to fill.

**An answer about someone else is thrown away.** Its `sub` must be the ID token's, as
OpenID Connect Core 5.3.2 demands. The request follows no redirect, or the access token
could end up elsewhere. It has 5 seconds and 1 MiB. The endpoint must use HTTPS, except on
the same computer, and otherwise counts as missing, so that no sign-in fails that worked
before. A signed answer (JWT) isn't read, since a provider sends one only if asked to.

**No failure gives or takes groups.** This is L5's rule for a missing claim. Sign-in goes on
with the groups as they were, and the log says why.

**The sign-in settings show the last problem with groups** of the last seven days: when,
and which of four kinds, but not whose. Someone else's success doesn't remove it. Often
only people without groups have the problem, because their provider leaves out the claim
instead of sending an empty list. It is saved in the transaction of the sign-in, under
the lock that all of them take, so it adds no new order of locks.

**No token is stored.** The access token is used at most once, during the sign-in. Both
tokens are gone when it ends.

**Administrators decide about signing out at the provider, for each provider**, with
`GIDORA_OIDC_SIGN_OUT=true`. It is off at first. It ends the person's session there, and
on a shared provider this can end other work too. Leaving it to each person would be one
more question whose answer they can't know. It is a setting of the server like all others
about providers, and the sign-in settings show it.

**Signing out there uses `client_id`, not an ID token hint.** RP-Initiated Logout 1.0
recommends the hint but allows either. A hint would have to be kept as long as the session,
which is up to 30 days, and has the person's name and address in it. Without one the
provider must ask the person whether to sign out there too. That is one more click, and on
a shared provider a sensible question.

**Gidora's session ends first.** Only then does the server look for the provider's address.
It waits at most two seconds, and only if it hasn't talked to the provider since it
started. Without an address, signing out simply ends here, as before. The answer to the
request has the address, and the web app goes there. If the provider is down by then, the
browser says so, and the person is already signed out of Gidora.

**Only sessions that began with the provider go there.** Sessions have their issuer already.
Someone who used a password or another provider never sees it.

**No GET signs anyone out.** The session ends with the same `DELETE` as before, which other
sites can't send. The provider sends people back to one fixed address,
`/rest/gidora/1/oidc/signed-out`. It takes no destination, always leads to the sign-in page
and touches no session. If `state` matches a cookie from signing out, that page says that
the provider has finished. Otherwise it says nothing.

**The mistakes of a provider can't break sign-in.** If its logout address is missing or isn't
HTTPS, people are signed out of Gidora only, and the log says so.

**CI uses a real zeroauthy for both.** Its Actions can add any claim to the ID token. The
check uses a claim inside one whose name is a URL. zeroauthy also sends such claims
from userinfo, but always in the ID token too. So the project's own provider tests the
userinfo endpoint.

## What changes

- `GIDORA_OIDC_GROUPS_CLAIM` can name a claim inside another one. `GIDORA_OIDC_SIGN_OUT` is new.
- `DELETE /rest/gidora/1/session` answers 200 with `url` if the browser should go on to the
  provider, otherwise 204 as before.
- `GET /rest/gidora/1/oidc/signed-out` is where the provider sends people back to.
- The sign-in settings have the claim, signing out and the last problem of each provider.
- A table `group_problems` with one row for each provider.

## Tests

Claims at every depth, names with dots, and settings from before. Userinfo with another
person, a redirect, an error, too much, no answer, and no question when it isn't needed.
Signing out with each kind of session, with the provider down, slow, without an address or
with a bad one, from another site, and coming back with and without `state`. In the
browser: signing out, the settings, three languages, and zeroauthy.

## Left for later

Asking the provider again during a session. Signed answers from userinfo. Being told by the
provider that someone signed out there (back-channel logout).
