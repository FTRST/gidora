# A8 Versions and releases

[Issue 217](https://github.com/occupysaas/gidora/issues/217) · [Plan](../superpowers/plans/2026-12-27-versions.md)

## Why

A team that ships something wants to know what the next release contains, how far it is, and in which
release a mistake was seen or fixed. Sprints say when people work on something, not when others get it.
Components say what an issue is about. Neither answers these questions.

**Not here:** reports about versions, release notes, a person responsible for a version, approvals,
events and notifications about versions, and links to related work.

## What a version is

A name, a description, a start and a release date, a place in the order of the project, and two marks:
released and archived. It belongs to one project. Whoever sees the project sees its versions. Whoever can
manage the project (`ADMINISTER_PROJECTS`) adds, changes, orders, releases, merges and deletes them.

- **Names** follow the rules of components: 1 to 255 characters on one line, unique in the project ignoring
  case. An ID wins over a name in JQL, which matters for versions called "2027".
- **Descriptions** have at most 16,384 bytes, as published.
- **Dates** are days without a time. Both are optional. The start can't be after the release. An empty
  text or `null` removes a date, and leaving it out keeps it.
- **Overdue** is a version that isn't released or archived and whose release date has passed. The API uses the day in
  UTC, because a request doesn't say where someone is. The page uses the day of the browser.
- **Order** is the project's own, from the earliest to the latest. New versions go to the end. `moveVersion` puts one
  after another one, one place earlier or later, first or last. Sorting by date was the alternative.
  Dates are optional and change, and teams plan versions before they have dates.
- **Tables:** `versions`, and one table `issue_versions` for both fields, with a mark that says whether the
  version fixes the issue or is affected. Two tables were the alternative. Every statement about versions would then exist twice.

## Archived versions

Archiving is for versions that nobody should choose any more. They stay on their issues, in columns, in the
history and in JQL by name. They aren't offered in forms, can't be given to an issue that doesn't have them,
aren't a target for moving issues, are left out of the JQL functions and come last in suggestions.
An issue that has one keeps it when someone changes its other versions, also through a list that names it again.
An archived version can still be renamed, ordered, restored and deleted.

## On issues

`versions` are those that the issue affects, `fixVersions` those that contain or will contain its solution. Each is
a list of `self`, `id`, `name`, `description`, `archived`, `released` and `releaseDate`, in the project's order.

- Writing takes IDs or names of the issue's own project, in `fields`, or in `update` with `set`, `add` and
  `remove`. Anything else is a 400, the same for a version of a hidden project and for an archived one.
- **A project without versions doesn't have the fields**, as with components. If a screen requires one
  and the project has only archived versions, it isn't required, because nobody could fill it in.
- The default screen gets both fields after the components, or at the end. Other screens stay as they are.
- **Workflows and rules:** the action that sets a field leaves versions out, because projects share workflows but not versions.
- **History:** one entry for each version that was added or removed, with ID and name.
- Webhooks carry the fields and their changes like any other.

## Releasing

`updateVersion` with `released: true` releases. `moveUnfixedIssuesTo` names a version, and issues that aren't finished get it as
fix version in place of the released one. "Not finished" means that the status isn't in the category for finished ones.

- The other version must be of the same project, neither released nor archived, and another one.
  `moveUnfixedIssuesTo` without releasing is a 400. If the version is released already, it's ignored, as published.
- The versions that an issue affects stay. Where a mistake was seen doesn't change with a release.
- The app always asks what to do with unfinished issues, and proposes to leave them. It also asks for the date and
  proposes today, or keeps the planned day.
- A release can be taken back. Issues that moved don't come back.

## Deleting and merging

`deleteAndReplaceVersion` takes one replacement for the fix versions and one for the affected versions. Without them
issues just lose the version. `mergeVersions` moves both fields to the other version and deletes the first.
The published text speaks only of the fix version. Taking it literally would silently lose the affected versions.

- A replacement is of the same project, another one, and not archived. It can be released: two released versions can be merged.
- The app has one dialog for both: delete, and choose what the issues get instead.
- `deleteVersion` is deprecated in the published description, so it's left out like all others.
- Replacing versions in custom fields isn't possible, because there are no custom fields with versions.

## Hidden issues

- **They change too** when a version is released, merged or deleted, because that happens for everybody.
  Neither the answer nor an error tells of them. The dialog says that hidden issues change as well, always, so that
  the sentence itself reveals nothing.
- **All counts are of issues that the caller can see**: on the page, in `getVersionRelatedIssues`, in
  `getVersionUnresolvedIssues` and in `issuesStatusForFixVersion`. The page says so, also always.
- The history of each issue says what it lost and got. Webhooks and notifications stay silent, as for other bulk changes.
- **Many issues:** a few statements for all issues, however many there are. Only their IDs are read.

## The page

`/projects/DEMO/versions` lists the versions that aren't released, and others by a filter in the address. Each has its
dates, a bar and three numbers: finished, in progress and to do, by the category of the status. The bar is never
the only sign: the numbers stand beside it. The name leads to a search for its issues.
Administrators get buttons to release, archive, edit, delete and move up and down.

Dragging was the alternative to the two buttons. It would need buttons as well for the keyboard and for touch, and
a list of versions is short.

## Search

JQL has `fixVersion` and `affectedVersion` with `=`, `!=`, `IN`, `NOT IN`, `IS EMPTY` and `IS NOT EMPTY`, by name or ID.
A name finds the versions of all visible projects that have it. One in a hidden project, or in the
trash, answers like an unknown name, and is never suggested. An issue without versions never fits `!=`.

| Function | Gives | With |
| --- | --- | --- |
| `releasedVersions()`, `releasedVersions(DEMO)` | all released versions | `IN`, `NOT IN` |
| `unreleasedVersions()`, `unreleasedVersions(DEMO)` | all others | `IN`, `NOT IN` |
| `latestReleasedVersion(DEMO)` | the last released one in the project's order | `=`, `!=`, and inside a list |
| `earliestUnreleasedVersion(DEMO)` | the first unreleased one | `=`, `!=`, and inside a list |

Archived versions don't count. Without a project, the first two take all visible ones. A hidden project gives the same error as a missing one.
If a function finds no version, no issue fits, and there is no error, because that's normal for a new project.

Sorting and comparisons such as `fixVersion < "2.0"` are left out: an issue can have several versions, and
versions of two projects have no common order. There are two columns. The simple search leaves versions out for the same
reason as components.

## Locks

Whoever changes a version locks its project first (`access.Require`), and so does whoever creates or edits an
issue. So no new lock is needed, and the order of the others stays as it is.

## The project

- A new key changes nothing. In the trash, versions can't be found, and come back with the project.
  Deleting a project for good deletes them.
- The demo has versions, and a reset replaces them.
- The published list of the versions of a board gives those of the board's project.

## The Jira import

Versions come over by name, for the issues that have them, with the description, the release date, and whether they
are released or archived. Jira's answer about an issue has no more, so start dates and versions without issues stay
behind. They are ordered by release date, and those without one come last. Names that differ only in case become one.
History entries about versions stay behind.

## Related work

The published operations store links to pages elsewhere on a version. They are left out: they need a table, four
operations and a form, and the description of a version can hold an address already.

## What changes

- A migration with two tables and the default screen.
- `internal/versions`: what a version is, its operations, counts and order. It knows nothing of how issues are saved.
- `internal/issues/versions.go`: versions on issues, releasing, merging and deletion. Reading and settling a list of named
  things is shared with components.
- `internal/jql`, `internal/search`, `internal/fields`, `internal/jira`, `internal/demo`.
- `web/src/projects/VersionsPage.vue`, and the forms, the issue page, the history, the columns and the suggestions.
  `web/mock/versions.ts` for the mock server.

## Tests

- Permissions, privacy, bad input, names, dates, order, overdue.
- Fields: create, edit, `update`, required, moves, history, hidden, foreign and archived versions.
- Releasing with and without moving, again, back; merging and deletion; hidden issues; a deletion next to an edit.
- JQL, functions and suggestions with two projects, one of them hidden, and the trash.
- The upgrade of a database with projects and a changed default screen.
- The browser: the page, releasing, the form, the issue page, a column, and the usual checks.
- Time isn't tested. It's tried by hand with 20,000 issues.

## Left for later

- Reports about versions, and release notes.
- A person responsible for a version, and approvals.
- Links to related work.
- Start dates and unused versions in the import.
- Events about versions for webhooks.
