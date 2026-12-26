# L6 – Several sign-in providers

Issue [#154](https://github.com/occupysaas/gidora/issues/154) · [Plan](../superpowers/plans/2026-12-26-several-providers.md)

## Why

An organization can have two identity providers, for example after a merger, or one
for its own people and one for partners. Until now one of them had to use passwords.

## Decisions

**Whoever runs the server sets the providers up**, not the web app, so that no
secret is in the database. The settings `GIDORA_OIDC_*` keep describing the first one.
`GIDORA_OIDC_PROVIDERS=partners` adds others by ID, each with the same settings under its
ID: `GIDORA_OIDC_PARTNERS_ISSUER`. Numbers instead of IDs would change their meaning when
one is removed. A file would be a second way to configure a server. An ID has
only letters and digits, so two IDs can't mean the same variable.

**The first provider's ID is always `main`.** The operator chooses only the others' IDs.
Settings in the database refer to IDs, and existing ones must keep their meaning without
anyone acting. A choice here could only break them.

**A mistake stops the start.** A listed provider needs an issuer, a client ID and a name.
A variable that belongs to no listed provider is refused too, because a misspelled
secret would otherwise only show when someone signs in. Messages name variables and
never contain a value. Two providers with **the same issuer** are refused: links
belong to the issuer and the person's ID there, so both would be the same people, and some
providers give another ID for each client. Two with the same name are refused, because
nobody could tell the buttons apart.

**Each provider has its own callback address**, `/rest/gidora/1/oidc/callback/partners`.
`main` keeps the one that is registered there. In a mix-up attack, one provider
gets a browser to bring it a code that another one gave out. An attempt is saved as a hash
of the issuer, client and callback, and one that arrives anywhere else is used up and
refused before any code is sent. This follows
[RFC 9700](https://www.rfc-editor.org/rfc/rfc9700#section-4.4.2) and works without help
from the provider. The parameter `iss` (RFC 9207) must match when it is there, and must be
there if the provider announces it.

**Another provider can't open an account that is in use.** The threat: someone at the
partners' provider, or its administrator, marks `ada@example.com` as verified there. If the
address were enough, they would be Ada here, although `main` protects her
well. The server would be as weak as its weakest provider. So:

- An account with any link gets no other one by its address, as before. This includes a
  link to a provider that is gone.
- An account with a password, or an administrator's, is linked by address only through
  `main`, which is what servers do today. The other providers can't.
- An invited account without either is linked by the first provider that verifies
  the address, as before.
- An email domain in the settings names the providers that it trusts. No other can
  create or link an account by an address there.

Everyone else adds a provider on the account page. The sign-in page doesn't say whether
an account has the address, only what to do if so. The log has the reason.

Making every provider equal would have changed how existing servers link people with a
password, or opened their accounts to a second provider.

**Adding a link needs both sign-ins.** It starts with a POST, which other sites can't send,
and the current password if the account has one that works. The attempt belongs to the
session and goes with it. The callback only counts in the same session, checked again under
the account's lock. The provider is asked to let the person sign in again (`prompt=login`),
or a browser that is signed in there as someone else would give that person access. The
address doesn't matter, nor whether it is verified. Without a password that works, an open
session is enough, as for creating an API token.

**The last way in stays.** With a password that works, all links can be removed after
entering it. Without one, another link to a provider that is set up must remain. That
one also keeps the account from being linked by its address again, so an open session is
enough. Links to a provider that is gone are shown by their issuer and don't count.
Administrators see whether someone has links and remove all of them at once, as before.

**One provider decides about groups and administrators**, chosen on the settings page and
`main` at first. Provider groups are only names. If two decided, people would gain and lose
groups depending on the button, and a partner's group `admins` could make
administrators. Signing in through another one leaves groups and rights alone. If the
chosen one isn't set up, nobody's change. While groups are in use, sessions from every
provider end after 12 hours, as now.

**Turning passwords off is shared.** An administrator who came through any provider that is
set up, and still has that link, can do it. People who only have a password must link a provider first, unless
`main` can link them. `gidora allow-passwords` is the way back.

**A provider that is gone:** its links stay but let nobody in, and the last administrator
who can sign in is counted without them. They work again when it returns. Sessions
that began there last until they end by themselves, as before.

**A slow provider only slows itself.** The sign-in page contacts none, each has its own
lock for discovery, and no database lock is held while waiting for one.

## What changes

- A link is unique for an account and issuer, no longer for the account.
- Attempts can name a session. Trusted domains are in a table with the provider's ID.
- `GET /rest/gidora/1/oidc` lists `providers` instead of one `name`. `oidc/link` lists
  links, and has a POST. `oidc/start` takes `provider`, and without it means the first.
- The sign-in settings have `providers`, `groupsProvider` and a provider for each domain.
- The sign-in page has a button for each provider, `main` first and then as listed.

## Tests

Two fake providers against PostgreSQL: mix-up in both directions with and without `iss`,
replay, takeover by address, linking in another session, unlinking both links at once,
domains, groups, the last administrator, one provider down or slow, and the upgrade
of a database. In the browser: two buttons, adding and removing a link, settings, and three
languages at 320 pixels.

## Left for later

Asking for a new sign-in before adding a link to an account without a password. Email
about a new link. SAML.
