# L4 – New accounts and required single sign-on

Issue [#93](https://github.com/occupysaas/gidora/issues/93) · [Plan](../superpowers/plans/2026-12-26-openid-accounts.md)

## Why

Adding every person by hand is the slow part of single sign-on, and as long as
passwords work, leaving the provider doesn't keep anyone out.

## Decisions

**Accounts by email domain.** Letting in everyone at the provider is dangerous
where people can sign up themselves. Groups need [L5](../paths/l5-openid-groups.md).
An administrator lists domains; an empty list, the default, turns this off.
There is no wildcard, and a subdomain is a domain of its own. The address must
be verified, as for linking. A new account is a standard one without any role.
An existing account with the address is linked as before, or refused if inactive.

**In the database, on a page for administrators**, not in the environment.
Whoever manages people often doesn't run the server.

**Turning passwords off needs a session from the provider.** Sessions now
remember the issuer they came from. Whoever clicks has just used the way in that
everyone will depend on. A link alone could be months old.

**Off means off.** Password sessions end, open password links are deleted, and
nobody can set or use a password. The check locks the setting's row, so a sign-in
at the same moment either fails or is ended. API tokens stay, because scripts
have no other way in. An administrator can still deactivate an account.

**The way back is a command,** `gidora allow-passwords`, for whoever has the
database. Removing the provider's settings doesn't turn passwords on by itself:
a typing mistake in a deployment shouldn't open another way in.

## What changes

`GET` and `PUT /rest/gidora/1/sign-in-settings`. `GET /rest/gidora/1/oidc` also
says if passwords work, so the sign-in page can leave the form out. A table with
one row, and a column for sessions. The demo turns passwords on, as it needs them.

## Tests

Domains, names, unverified addresses, two tabs, deactivated accounts. Each
password operation while off. The command. CI does it with zeroauthy as well.

## Left for later

Groups (L5). Removing accounts when someone leaves (SCIM).
