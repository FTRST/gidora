# D1: Store email addresses in lower case

[Issue 294](https://github.com/occupysaas/gidora/issues/294) · [Plan](../superpowers/plans/2026-12-27-lowercase-emails.md)

## Why

Sign-in ignores case but an invitation or import can keep capitals. Every writer
should store the same spelling and every reader should see it.

## Decisions

| Where | What happens |
| --- | --- |
| users.email | add-user -email, invitations, createUser, OIDC creation, SCIM and imports (including generated addresses) all go through the same trigger. Read back the saved value for createUser. The add-user confirmation echoes the argument. |
| Account readers | Password and Basic token sign-in, OIDC linking, SCIM, JQL, import-jira -admin, comparison and matching use SQL equality. People, pickers and suggestions search substrings. Existing visibility rules stay. Sessions, OAuth grants, lists, notifications and password mail read the stored address by ID. |
| scim_users.user_name | Lower names containing @, including the fallback address. Keep other names as sent. RFC 7643 sections 4.1.1 and 4.1.2 and the User schema set caseExact to false for userName and emails.value. Providers get the saved spelling and one primary address from users. email_type is a label. |
| jira_run.email and people | Lower the import login and each person's EmailAddress in the JSON map. Keep IDs, names and project data. Lower list and preview responses too. The projects array has no addresses. |
| import-jira -email and -people | Remote Basic credentials and the editable source CSV (also usable offline) stay as supplied. CSV matches, including batches, go through PostgreSQL on import. |
| demo_accounts.email | Lower the optional reset markers. Merge duplicate markers because the table holds only a set of addresses. |
| Settings | account_domains holds domain names. Use PostgreSQL to fold domains for settings and trust checks. email_settings holds a switch. GIDORA_SMTP_FROM and GIDORA_SMTP_USERNAME are external sender configuration and credentials, including XOAUTH2. Leave them alone. |
| Other data | OAuth clients and OIDC subjects use identifiers. Development data discards email. Free text, mailto links, display names, properties and historical payloads are not address fields. |

Use a before trigger and a column check. A domain check would reject a
mixed-case input before the trigger could change it. A check alone would
also force every writer to do the conversion. Go folding can disagree with PostgreSQL.
Keep the existing database locale, including dotless lower-case I in Turkish.
For example, I and i can identify different accounts there. Use the same
locale on restore. Compare the spelling as text in checks because
citext equality would accept capitals.

Use an email_address domain over text or already installed citext. Bind the
extension's equality operator in a small SQL function at migration time so it
also works outside the search path. Comparing citext with text directly
can select text equality and miss the index. In the text version only the
input needs lower(). PostgreSQL can inline it. Cast results to
text for pgx. Unnest input arrays as text and compare each value. There is no
address ANY or ILIKE query. Substring searches use strpos.
A SCIM PATCH can compare two unsaved values. Lower both in SQL, including
the fallback user name. Reuse the comparison under the account lock to
decide whether to invalidate a password link.

The original users_and_projects migration creates the unique users_email on
lower(email) and no later migration drops it. Check anyway under the table lock
before replacing it with a unique index on email. Never merge accounts.
The SCIM index already enforces lower(user_name) per provider for live rows.
Deleted rows and rows from separate providers stay separate.
The single import row keys people by ID, so repeated addresses lose nothing.
Migration runs under the store lock without an audit actor. Keep the existing
private audit columns and runtime lock order. The audit trigger compares
the saved values after normalization and records only the field name.
No project locks change.

## What changes

Migrate current data, enforce future writes and change lookups. No new routes,
permissions or screens. Document the extension requirement for restores.

## Tests

Upgrade populated databases with and without citext. Check direct writes,
duplicates, API privacy, audit markers and SCIM filters. Install citext in
a separate schema in the test database. Skip when unavailable outside
Actions. In Actions a missing extension fails the test. Check the plan
without measuring time. On both databases try the following
in psql. Look for users_email and an Index Cond, even with a small table.

```sql
BEGIN;
SET LOCAL enable_seqscan = off;
EXPLAIN SELECT account_id FROM users WHERE email_matches(email, 'ADA@example.com');
ROLLBACK;
```

## Left for later

Address verification, other text indexes and changing the database locale.
