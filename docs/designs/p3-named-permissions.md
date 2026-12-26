# P3 Named permissions

[Issue 72](https://github.com/occupysaas/gidora/issues/72) · [Plan](../superpowers/plans/2026-12-26-named-permissions.md)

## Why

Clients need to know which actions to offer. Today the browser guesses from
roles. Permission schemes will make those guesses wrong.

## Decisions

Keep one fixed grant table in internal/access until P4. Pass the roles it
selects to SQL for filtering before paging. Keep visible_projects for reads.
Keep the project and account locks and read membership again after waiting.
A hidden project still gives 404 before a missing grant can give 403.

| Permission | Viewer | Member | Administrator | Lead | Server admin without membership | Outsider |
| --- | --- | --- | --- | --- | --- | --- |
| BROWSE_PROJECTS | yes | yes | yes | yes | yes | no |
| CREATE_ISSUES, EDIT_ISSUES, DELETE_ISSUES | no | yes | yes | yes | yes | no |
| TRANSITION_ISSUES, SCHEDULE_ISSUES, ASSIGN_ISSUES | no | yes | yes | yes | yes | no |
| ASSIGNABLE_USER | no | yes | yes | yes | no | no |
| MODIFY_REPORTER | no | no | no | no | yes | no |
| ADD_COMMENTS, EDIT_OWN_COMMENTS, DELETE_OWN_COMMENTS | no | yes | yes | yes | yes | no |
| DELETE_ALL_COMMENTS, MANAGE_WATCHERS, ADMINISTER_PROJECTS | no | no | yes | yes | yes | no |
| ADMINISTER, CREATE_PROJECT (global) | no | no | no | no | yes | no |
| USER_PICKER (global) | yes | yes | yes | yes | yes | yes |

Nobody may edit another person's comment, so omit EDIT_ALL_COMMENTS.
Only active Members and Administrators can be assigned, even for a server
administrator. USER_PICKER searches only people already visible to the caller.
The lead always has Administrator. Server administration is independent of role.

Use one context per lookup. An issue uses its project. Without context a
project permission means at least one visible project grants it. Reject
unknown keys and unsupported contexts to catch mistakes. Bulk checks use
explicit IDs, omit hidden and missing objects alike and restrict checks of
other active accounts to server administrators. Limit each request to 10,000 checks to
avoid multiplying large lists. All three operations are in the contract.

## What changes

Issue writes ask for the action being taken. Assignment also checks the
target. A changed reporter still gives a field error for a non-admin, so a
mixed edit can report both people errors and save nothing. Rank and backlog
use SCHEDULE_ISSUES. Due date remains an ordinary edit.
The migration lets assignable_users take the roles as an argument. It leaves
existing assignments and memberships alone.

Each page loads permissions once per context and shares them with children.
Refresh them after membership changes instead of caching across pages.

## Tests

Exercise the matrix through HTTP and compare each answer with the action.
Cover old keys, hidden objects, mixed edits and bulk results. Check the
browser with partial grants, a failed request and three languages.

## Left for later

P4 moves grants into the database. Custom roles and schemes come later.
