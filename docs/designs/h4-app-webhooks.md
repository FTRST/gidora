# H4 Webhooks that programs register

[Issue 211](https://github.com/occupysaas/gidora/issues/211)

## Why

A program following work needs updates without repeated searches. Whoever
allowed it must be able to stop them, including retries already waiting.

## Decisions

All five operations list both read:jira-work and manage:jira-webhook.
Require both on an access token. Close the site webhook routes to programs,
even for an administrator. Otherwise a program could bypass withdrawal.
Use the exact grant as owner. Replacing it never transfers subscriptions.

Keep H1's queue, retries and H2's record of tries. Cascade removal from the
grant. A view checks both scopes, active accounts and programs and both
expiry dates. Use it to queue, claim and check again before posting. Check
project membership, archive, issue level and comment limits at collection
and delivery. Rebuild failures with current rights. Never save sent bodies.
A POST already handed to the network may finish. Keep locks out of network
calls so withdrawal can complete during one.

For deletion, send just the deleted ID, checking the surviving project
or issue. Skip restricted issues and limited comments, since their access
rules disappear with them. Never report lost access. Match issue deletion
before removal. For other issues match JQL at delivery. Accept literal
comparisons on supported built-ins and AND/OR. Match field IDs against
visible history. Sprint events have no issue and ignore issue filters.
A15 is now present. Queue single issue property writes with their key,
filter by exact key and read the current value on send. Deletion sends the
key only. Keep bulk changes silent like other H1 events. Refuse version
events since H1 has no source.
Accept project, issue key, type, priority, status, assignee, reporter and
parent with =, !=, IN and NOT IN. Refuse ordering and functions.

Return failed tries from the last 100 attempts within seven days. Group
equal milliseconds on a page so an exclusive after cursor loses no ties.
Drop hidden failures entirely. Recheck the grant and audience after writing
the body. Registration takes key share on the owner before locking the
program and grant, outside project locks. Use A26's delegated identity. H3 already deletes grants on account
deactivation and program edits. Sweep expired hooks with old deliveries.

Serialize registrations on the program to enforce limits. Use five
per grant, 100 per program and 1–100 entries per call. Give each 30 days
from registration or renewal. Allow one HTTPS destination per grant on
a registered HTTPS origin. Disallow loopback registrations. Reuse the
outbound network policy at connection. Derive a separate signing key from
the registering access token and URL. Both kinds of program can keep this
key without keeping the token or needing the client secret.

Use two additional senders in the H1 worker, oldest due first. Keep the
eight site senders. Limit waiting to 200 per program webhook. Check on
insert and trim concurrent excess at claim. Enqueue after project and
issue locks with key share, skipping removal in progress. Claim the
webhook before its events. No new project locks.

## What changes

Extend webhooks and the contract. Show counts in both
program lists. Keep H2 for site settings because it exposes destinations,
queries and controls. Use the existing audit writer for registration
changes. Keep token material, filters and URL paths out of history.

## Tests

Check the two scopes, ownership, origins, mixed registration, caps and
expiry. Test hidden issues, comments, archive, filters, signatures, failed
pages, withdrawal during a POST and program changes. Check both lists in
three languages at phone width.

## Left for later

Property queries, epic label filters, version events, and reporting
deletion where the audience cannot be checked again.
