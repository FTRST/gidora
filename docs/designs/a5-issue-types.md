# A5: Issue types that administrators define

Follows [statuses in the database](s1-statuses-in-database.md),
[comment and resolution](s8-comments-on-moves.md) and
[field contexts](f8-field-contexts.md). The steps are in the
[plan](../superpowers/plans/2026-12-26-issue-types.md).

## Why

Every project has Task, Bug and Story. A team that handles incidents, requests or
experiments has to press them into these three, and then can't search for them,
give them their own fields or see them apart on a board.

**Done means:** server administrators add, rename and delete types and choose their
icon. A scheme says which types a project offers, in which order, and which one
a new issue starts with. Everything that knew three types works with any.

**Not here:** sub-tasks and epics (A6), a workflow for each type (A18), uploaded icons
(A16), properties of types (A15).

## Where the three types were built in

| Place | Now |
|---|---|
| `internal/metadata`: the list, its API format | Reads tables. |
| `internal/projects`: types of a project, `project/{key}/statuses` | The project's scheme. |
| `internal/issues`: reading, creating, editing, history, create metadata, allowed values | The project's scheme. An issue carries its type's name. |
| `internal/fields`: types of contexts and screens | Any type. |
| `internal/workflows`: type IDs in requests | Any type. |
| `internal/search`: JQL values, suggestions | Types that the viewer knows. |
| `internal/jira`: mapping by name | Types of the new project. |
| Web app: forms, search builder, screens, field settings, boards, mock server | What the server answers. |

Notifications, emails, rules, saved filters and boards store no type.

## Decision 1: tables

`issue_types` holds ID, name, description and icon. The three keep IDs 1 to 3, new ones
start at 10000. Names follow statuses: 1 to 60 characters on one line, unique ignoring
case, and not only digits, because JQL reads those as an ID first. The app translates
the three while their names are unchanged.

`issue_type_schemes` holds name, description, default type and which scheme is the
default one. `issue_type_scheme_items` holds the ordered types. A project points to
one scheme, never to none. Existing projects get the default scheme with Task, Bug
and Story, so nothing changes for them. The upgrade writes no issue.

The alternative was a list of types for each project. It is simpler, but the
published operations share schemes, and a change for twenty projects would be twenty changes.

## Decision 2: a new type belongs to no scheme

In Jira the default scheme has every type. Here a new type is offered nowhere until
an administrator adds it to a scheme. Otherwise each new type would appear at once in the
forms of every project that uses the default scheme, and everyone would learn its name.
It follows that types can also be removed from the default scheme, under the same rules
as from any other. The scheme itself can't be deleted.

## Decision 3: who sees names

Server administrators see every type. Others see the types of projects that they can see, as
the published description says. An issue's type is always offered by its project, so this covers
the types of all issues they see. For anyone else a type answers like one that doesn't
exist: in lists, by ID, in JQL and in its suggestions. Only administrators see schemes.

## Decision 4: an issue's type is always one that its project offers

This one rule keeps forms, filters and privacy simple. So these are refused, with the
number of issues in the way:

- taking a type out of a scheme while issues in its projects have it,
- giving a project a scheme without a type that its issues have.

Both answer 400 as published. The alternative, changing the issues along the way, would hide a
large change behind a small button, and the published operations have no place for the
replacement. The web app says how many issues there are and links to a search for them.
Issues in deleted projects count too. An administrator can't change those, so that answer
is 409 with the projects to restore or delete for good, as for statuses.

An edit can choose only offered types. Field contexts and required fields already
follow the new type of the same request. There is no bulk edit yet.

## Decision 5: deleting a type

As published, `alternativeIssueTypeId` is needed if the type is in use, and its absence gives 404.
In use means that issues have it, or that a field context is only for it.

- The issues get the other type with an entry in their history, but no notifications, as
  with resolutions. All change or none.
- Every project with such issues must offer the other type. Otherwise 400.
- The last type of a scheme can't be deleted, so no project is without types.
- The other type takes the old one's place in field contexts. Without one, the old type is
  dropped. A context is never left with an empty list, because that means every type.
- Screens chosen for the type go with it. Its issues then use those of their new type.
- A scheme whose default it was gets the other type as default if it has it, else none.

Saved filters and boards that name a deleted type say that the value is unknown, as with resolutions.
So does a search by someone who sees no project that offers the type, even for the built-in ones.

## Decision 6: locks

One advisory lock, `issue types`. Changes to types and schemes take it alone.
Creating an issue, changing its type, restoring a project and saving a page of an import share
it. So an issue can't get a type while that type leaves its project. Field contexts and screens
name types too, but they and the deletion of a type already share the screens lock.

Its place is after the issue and its workflow and before the resolutions lock:

> workflow changes, projects, permission scheme, security scheme, groups, roles, screens,
> issue and workflow, **issue types**, resolutions

Deleting a type changes issues, so it takes the locks before it too: workflow changes, all
projects, screens. Editing an issue without changing its type therefore needs no new lock.

The alternative, locking the scheme's row, needs one more lock for types that are in no scheme, and
two locks can be taken in the wrong order. Types change rarely.

## Decision 7: icons

Twelve drawings of our own in the style of the other icons. Their outlines differ, so
they can be told apart without color. The number of the drawing is the `avatarId` in the API, and
another number gives 400. `iconUrl` is left out, because the drawings are part of the app and
there is no picture to load. Uploads come with A16.

## Decision 8: the default type

A scheme can name one. Forms start with it, otherwise with the first type. The app gets
it from the list of types for new issues, whose published format allows additional fields:
`defaultIssueTypeId`. A request that creates an issue must still name its type.

## Decision 9: one own operation

`GET /rest/gidora/1/issue-types` gives administrators all types with their number of issues,
and all schemes with their types and projects. The published operations need four paged requests
that may disagree. All changes use the published operations.

## Decision 10: the import from Jira

It still matches by name, now against the types that the new project offers. An issue with
another type becomes a Task with a label naming its type. If Task was renamed or removed it
becomes the default type, or the first one. To keep an own type, add one with the same name to the default
scheme before the import. Creating types during the import can come later: it would have to change the
scheme that other projects share.

## What changes

- Migration, `internal/metadata`, a package `internal/issuetypes` for the operations.
- The places in the table above.
- Settings page "Issue types" with types and schemes. The project page shows the project's types, and
  administrators choose its scheme there.

## Tests

- Each operation: normal, bad input, not an administrator, not signed in.
- A person outside the project doesn't learn a type's name from lists, by ID, JQL or suggestions.
- Issues of a new type: create, edit, history, search by name and ID, boards, contexts and screens.
- Deleting with and without a replacement, contexts for the type, the trash, the last type.
- Creating issues while a type leaves the scheme never leaves an issue with a type that isn't offered.
- The upgrade of a database with issues, contexts and screens.
- Browser: the settings page, the project's scheme, forms, at 320 pixels in English dark, German light and
  Hebrew light, with axe.

## Left for later

- Sub-tasks, epics and levels (A6). Requests for them get 400.
- Properties of types (A15), with those of other things, since they share one store and one set of limits.
- `issueTypeScheme` when creating a project. Choose the scheme afterwards.
