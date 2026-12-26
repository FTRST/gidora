# L5 – Groups from the identity provider

Issue [#94](https://github.com/occupysaas/gidora/issues/94) · [Plan](../superpowers/plans/2026-12-26-openid-groups.md)

## Why

Organizations already keep their teams at the provider. Repeating them by hand in
Gidora is work, and someone who changes teams keeps the old access.

## Decisions

**The groups come from a claim in the ID token.** The token is verified already.
The userinfo endpoint would add a request that can fail, and a provider's own API
would need code for each provider. The claim is `groups` unless
`GIDORA_OIDC_GROUPS_CLAIM` names another. `GIDORA_OIDC_SCOPES` asks for more scopes,
because some providers send groups only then.

**A list of texts, or one text.** An empty list or text means no groups. Anything
else, such as a list with a number in it or more than 1,000 names, can't be used.
Reading only part of it would take groups away from people who still have them.
Names over 255 characters are skipped, since no mapping can have one.

**A claim that is missing or can't be used changes nothing** and is logged without
saying whose it was. A provider that was set up wrongly must not empty every group.
An empty list does remove the person from all of them.

**Administrators map names to groups**, many to many, on the sign-in settings page.
Creating a group for every name at the provider would fill Gidora with groups that
nobody uses. Names compare exactly, because two groups at the provider may differ
only in case. Built-in groups can't be chosen: their members follow from the accounts.

**A group with a mapping is managed by the provider.** Nobody can change by hand who
is in it, or the next sign-in would undo it. It can be renamed, deleted and given
roles. Its members stay until their next sign-in, and so they do when the last
mapping goes and it is an ordinary group again. It also stays managed while the
server runs without a provider, and the settings page still shows the mappings then,
so they can be removed.

**Administrators can come from groups too.** Once such groups are chosen, each sign-in
through the provider gives or takes the rights, whoever gave them before. The page
says so beside the field. The last active administrator who can sign in keeps
the rights. Someone can sign in if they have a link to the current provider, or a
password while passwords work. Invitations from old releases may look as if they had
a password; see [L2](l2-openid-pages.md).

**A removal takes effect at the next sign-in, after at most 12 hours.** The provider
doesn't tell Gidora about changes. While anything is mapped, sessions from the
provider end after 12 hours, also those that began before. Asking the provider again
in the background would need long-lived tokens in the database. Sessions with a
password and API tokens don't end, and someone who never signs in again stays in
their groups. For someone who must leave at once, an administrator deactivates the
account, which ends all of these.

**Locks.** Every sign-in through the provider takes the lock for account
administration first, so two of them can't remove the last two administrators, and
no mapping changes meanwhile. Then come the person's row and, in the order of their
IDs, only the groups that the person joins or leaves. Changes in a project hold the
groups that allow them (`access.LockRoles`), so one that is under way finishes first.
Such a change can hold several groups in another order. PostgreSQL then ends one of
the two, and a sign-in starts its transaction again.

## What changes

A table `provider_groups` and a column for the administrators' groups. The
sign-in settings read and change both; a client that leaves them out keeps them.
The list of groups says which are managed. Adding someone to a managed group or
removing them answers 400.

## Tests

Claims of every kind, many to many, the empty list, exact names, roles in a project,
the last administrator, two sign-ins at once, sessions, unmapping, and refusals by
hand. Both pages in the browser.

## Left for later

SCIM, groups from the userinfo endpoint, and a claim inside another claim. The check
against zeroauthy has no groups yet, because it isn't known how its seed file sets them.
