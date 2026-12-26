# P9 More choices for permission schemes

[Issue 141](../paths/p9-scheme-choices.md) · [Plan](../superpowers/plans/2026-12-26-scheme-choices.md)

## Why

Administrators want new projects to start with their chosen grants. A team
may also let the reviewers named on one issue edit it or comment on it.

## Decisions

**Choose once at creation.** A server administrator confirms the choice on
Permission schemes. A separate Gidora PUT avoids changing the default by
saving an old copy of a scheme. The last choice wins. A single protected row
points to the scheme. The database uses it for inserts from the app, API
and Jira. New projects get that scheme's grants, including grants to people
without roles. Existing projects keep their scheme.

- Keep ID 1 only as the initial choice, including in mock fixtures and old
  tests. Read, sort and refuse deletion (409) by the current choice.
- Replace ON DELETE SET DEFAULT with a foreign key that refuses deletion.
  Live and trashed projects keep P8's checks. Never substitute a scheme
  on restore. The mock records each assignment and grants nothing if missing.
- Remember the scheme ID when an import starts. For old running imports
  require ID 1 as before. Refuse a different assignment between pages.
  Publishing keeps the assignment even if the default changed. The scheme
  remains shared and edits to its grants still apply. J2 hides unfinished work.

**People in fields.** The contract gives PermissionHolder string properties
but no spelling or example for this case. Use userCustomField and a field
key such as customfield_10001 as parameter and value. Also accept the numeric
ID. The exact Jira form is uncertain. Only one-person and multi-person fields
qualify. Use the same permissions as reporter and assignee. Other permissions
get 400. A field never opens a project or a hidden issue. Anyone who can edit
the field can give these permissions to others or themselves on later requests.

**Read before writing.** Lock the project and its grants as in P6. Lock the
issue and share the screen revision that field trash, restore and deletion
change. Read permissions in a fresh snapshot. This also covers changes that
don't write fields. Expect indexed probes by issue and field in custom_values
and by scheme in permission_grants. Keep the existing index by field and
account for lists. No separate list of people to synchronize.

**Trash suspends grants.** This is the field's disabled state. Keeping them
active would give access through invisible values. Allow existing grants to
survive a save. Restore reactivates them. Permanent deletion drops them.
Show the number of distinct affected schemes before both actions.

## What changes

Extend issue_permissions, scheme reads and writes, field usage and the
conditional reasons for project administrators. Permission checks already
read the view. Notifications depend on visibility, which stays the same.
Update the mock, scheme pages, field dialogs and import warning.

## Tests

Check creation, import, deletion, privacy, old values, field lifecycle,
invalid holders and both permission APIs. Exercise both choices in the
browser and check narrow dialogs in English, German and Hebrew.

## Left for later

Group fields do not exist here. Security levels stay separate. Letting field
editors hide or reveal an issue needs a separate decision.
