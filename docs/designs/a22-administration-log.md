# A22 Administration log and server settings

Issue [231](https://github.com/occupysaas/gidora/issues/231)

## Why

An administrator needs to explain a change in access even after a rename,
a provider sync or permanent deletion. Issue history cannot answer that.

## Decisions

Call audit.Record inside the writer's transaction with the actor and origin.
A generic database trigger would have to guess both. Use transaction-local
attribution and table-specific row hooks with explicit safe columns for
the actual before and after images. This also covers batches, cascades and
workers. A second read could race, and copying request bodies would store
secrets and miss defaults. No extra locks on business rows. Log inserts
follow the existing locks. Settings lock only their own row.

Keep IDs and historical display names through removal until expiry. Values that
are IDs carry the name of the time, and rows that join two things are added or
removed under the name of what they belong to. Suppress
address-like names. Only record that addresses, credentials, queries and
free-form payloads changed. Show only the host of a webhook. No sessions,
own preferences, issue activity or reads. Only active server administrators
can read this server history, including evidence of permanent deletion.

Keep entries 180 days by default (30–3650). Refuse updates and allow only
cleanup of expired rows. Use ordinary snapshot reads with time, actor,
category and text indexes. Newest first, then descending ID. UTC calendar
days include both ends.

The published audit operation is deprecated but requested explicitly.
Keep its wire format. The board operation already owns getConfiguration,
so call the platform one getServerConfiguration in generated clients.
Expose UTC with retention. Leave environment settings and arbitrary
application properties alone. Render up to 500 characters as plain text.
Use a revision per text change for local dismissal per browser and account.
Only the public announcement can appear before sign-in.

## What changes

| Writers under internal | Recorded changes |
|---|---|
| auth/auth, people, email, oidc_link | CLI and admin account creation, account state, password links, provider release and unlink, mail settings |
| auth/sign_in_settings, provisioning, provider_groups | password policy including CLI recovery, domains, mappings and provisioning access |
| auth/handlers, oidc, scim, scim_users, scim_groups | provider creation, updates, deactivation, links, groups and membership |
| users/groups | group lifecycle and membership |
| projects/projects, roles, role_admin, trash/trash | project lifecycle, lead, schemes, roles, default and individual or group assignments |
| schemes/schemes, grants, security_write | schemes, grants, defaults, security levels and members |
| workflows/service, status, drafts and workflow saves | statuses, workflows, transitions, assignments and drafts |
| resolutions/resolutions, issuetypes/types, schemes, linktypes/linktypes | resolutions, issue types and schemes, link types |
| fields/fields, contexts, options, screens | definitions, trash, contexts, defaults, options, screens and assignments |
| notifications/devices | server push switch |
| webhooks/webhooks, send | registration, settings, rotation, stops and removal |
| automation/automation, run | rule creation, edit, enable, disable, takeover and removal |
| jira/import, project, accounts, workflow, fields, page | imported administrative objects and membership |
| server/administration | announcement and retention |

Add administration links on People, a searchable log with expandable
changes and a settings form. Show the announcement in the app shell.

## Tests

Classify write operations and check their coverage. Exercise rollback,
privacy, redaction, expiry, paging, invalid input and announcement audience.
Check dismissal, forms, keyboard access and phone width in three locales.

## Left for later

Cross-device dismissal, export and environment configuration history.
