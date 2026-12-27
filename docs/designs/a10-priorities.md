# A10: Priorities that administrators define

Issue: [#219](https://github.com/occupysaas/gidora/issues/219), part of [#41](https://github.com/occupysaas/gidora/issues/41)

Follows [issue types that administrators define](a5-issue-types.md) and
[statuses in the database](s1-statuses-in-database.md).

## Why

Every project has the same five priorities: Highest, High, Medium, Low and Lowest.
A team that handles incidents, requests or support has to press them into these five,
and can't choose which priorities a project offers or what a new issue starts with.

**Done means:** server administrators add, rename, recolour, reorder and delete
priorities, choose their icon and the default one; a scheme says which priorities a
project offers, in which order, and which one a new issue starts with. Everything that
knew five priorities works with any. **Not here:** computed priorities, uploaded icons
(A16), a name for each language (as with statuses).

## Decisions

**Tables and schemes.** `priorities` holds ID, name, description, colour, icon and
position; the five keep IDs 1 to 5, new ones start at 10000. Names follow issue types:
1 to 60 characters on one line, unique ignoring case, not only digits (JQL reads names
as IDs first). `priority_schemes` holds name, description and default priority;
`priority_scheme_items` holds its priorities. Scheme 1, the default, offers the five in
order with Medium as default; existing projects point to it, so nothing changes and the
upgrade writes no issue. A new priority belongs to no scheme, as A5 decided for types,
not to the default as Jira does: it would appear at once in every project's forms. The
default scheme can lose and gain priorities like any other, but can't be deleted. One
position per priority, changed by `movePriorities`, orders every scheme and JQL: the
published `movePriorities` names no scheme, and Jira's JQL orders by the global list.
An order per scheme would need an own operation and leave JQL without one order.

**The default priority.** A scheme names one default priority, or forms start with its
first. `setDefaultPriority` sets the default of the default scheme (the server's
default), and `id` null clears it; create metadata and a new issue without a priority
use the project's default, or first. `isDefault` marks the server default, or the
scheme's default in a scheme's list.

**Who sees priorities and schemes.** Server administrators see every priority and all
schemes. Everyone else sees the priorities of projects they can see, as the published
description says; for anyone else a priority answers like one that doesn't exist (404
by ID, absent from lists, unknown in JQL and suggestions). Only administrators read or
change schemes; the five are in the default scheme, so all signed-in people see them.

**An issue's priority is always one that its project offers.** So these are refused
with 400 and the number of issues in `errors.issues`: removing a priority from a scheme
while its projects' issues have it; giving a project a scheme without a priority its
issues have; removing the last priority of a scheme. Requests with `mappings` are
refused with 400: Gidora doesn't change issues during a scheme edit. Issues in deleted
projects count too: such changes answer 409 with keys in `errors.trash`. A workflow
action naming a priority the project doesn't offer turns its rule off as
`invalidAction`, rather than doing nothing: automation rules (#258) set a priority
through `issues.CheckAction` like the actions after moves.

**Deleting a priority.** `deletePriority` takes `replaceWith`; without issues, no
replacement is needed. With issues it is required and must differ from the deleted one;
its absence gives 400 "The newPriority has to be provided." Every project whose issues
have the priority must offer the replacement, else 400 naming the projects and counts.
Issues get it in the same transaction, with history and no notifications. A scheme
whose default it was gets the replacement if offered, else none; the last priority of a
scheme can't be deleted. Issues in deleted projects give 409 with keys in `errors.trash`.
The answer is 303 with a finished task, as `deleteResolution`.

**How a priority looks without colour.** The name is always written out next to the
colour, in forms, cards, the issue page, history and search; colour is only a background
or bar behind the name, never the only difference. Colours are 3 or 6 hex digits with
`#`; the five keep today's, new ones a neutral grey. Each priority has one of six own
drawings in `avatarId` with different outlines, shown where there is room, as issue
types do; `iconUrl` is refused. Text on the colour passes the contrast checks in light
and dark. The five are translated while their names are unchanged.

**The operations.** Built: `createPriority`, `updatePriority`, `getPriority`,
`deletePriority`, `movePriorities`, `setDefaultPriority`, `getPrioritySchemes`,
`createPriorityScheme`, `updatePriorityScheme`, `deletePriorityScheme`,
`getPrioritiesByPriorityScheme`, `getProjectsByPriorityScheme`,
`getAvailablePrioritiesByPriorityScheme` and `searchPriorities` (`projectId` now limits
to projects the viewer sees). `getPrioritySchemes` filters by `priorityId`, `schemeId`,
`schemeName`, `onlyDefault`, orders by name, ignores `expand`; 422 isn't used (no
limit); schemes answer 201 with the new ID, updates and deletes 204. Left
out: `suggestedPrioritiesForMappings` (Gidora refuses scheme changes that need a
mapping) and the deprecated `getPriorities` (covered by `searchPriorities`); `mappings`
are refused with 400. `GET /rest/gidora/1/priorities` gives administrators all
priorities with issue counts and all schemes in one answer (`api/overlay.json`);
choices and changed rows: `docs/compat/decisions.md`.

## What changes

- Migration `0071_priorities.sql`: the tables, `visible_priorities`, `projects.priority_scheme_id`, the
  foreign key on `issues.priority_id`; no issue row changes. `internal/metadata` reads
  priorities and schemes; a package `internal/priorities` for the operations and the
  catalogue, as `internal/issuetypes`.
- `internal/projects`, `internal/issues` (offers, forms, history), `internal/search`
  (JQL values and order), `internal/jira` (import by name) and `internal/rules`
  (workflow actions) as above; `metadata.PriorityMedium` goes.
- Settings pages "Priorities" and "Priority schemes" in `web/src/fields`; the project
  page shows the project's scheme; `PriorityName.vue` with drawing and colour.
- `web/mock` follows; new operations go into the contract and its types;
  `docs/compat/decisions.md` gets the rows. The `priorities` advisory lock is 712407, after
  issue types and before resolutions: alone for changes, shared by issue changes.

## Tests

- Each operation: normal, bad input, not an administrator, not signed in.
- Someone outside the project doesn't learn a priority's name from lists, by ID, JQL
  or suggestions.
- A new scheme's priorities: create, rename, recolour, reorder, delete with and without
  a replacement, the default; issues in a project whose scheme changed; create metadata.
- Removing a priority from a scheme, assigning a project and removing the last priority
  refuse with counts; a project in the trash gives 409.
- Deleting a priority with issues in deleted projects gives 409; a replacement a
  project doesn't offer gives 400; issues get it with history.
- `movePriorities` changes the order in every scheme and in JQL `ORDER BY priority`; a
  rule whose action names a priority the project doesn't offer is turned off as
  `invalidAction`.
- The upgrade of a database with issues: IDs, names, colours and history unchanged.
- Browser: settings pages, forms, issue page and board badges at 320 pixels in English
  dark, German light and Hebrew light, with axe; colour is never the only difference.

## Left for later

- Computed priorities (out of scope), uploaded icons (A16), names per language (as with statuses).
- A different order in one scheme needs an own operation and a JQL rule.
- Properties of priorities (A15), with those of other things.
