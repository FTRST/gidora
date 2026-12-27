# A7 Components

[Issue 216](https://github.com/occupysaas/gidora/issues/216) · [Plan](../superpowers/plans/2026-12-26-components.md)

## Why

A project has parts: the shop, the basket, the warehouse. Teams want to file each issue under
the parts it is about, find it there, and have it reach the person who looks after that part.
Labels do this badly: anyone can add one, misspell it, and nobody is responsible for it.

**Not here:** components over several projects, events and notifications about components, and
functions such as `componentsLeadByUser()`.

## What a component is

A name, a description, a lead, and a rule for new issues. It belongs to one project.
Whoever sees the project sees its components. Whoever can manage the project
(`ADMINISTER_PROJECTS`) adds, changes and deletes them.

- **Names** are 1 to 255 characters on one line, and unique in the project, ignoring case.
  Two projects can use the same name. A name of only digits is allowed: like
  sprints and security levels, an ID wins over a name in JQL, and suggestions then give the ID.
- **Tables:** `components`, and `issue_components` for which issues have them. An array on the
  issue, as for labels, was the alternative. It couldn't keep deleted components out, and
  counting would read every issue.
- **Renaming** touches no issue. The history keeps the name of that time.

## The lead

- A new lead is an active person who can see the project. Anyone else gives the same answer
  as an unknown account. Keeping the present lead always works.
- **A lead who left or was deactivated stays named**, but gets nothing new. Readers see the
  name, as they see the reporter and assignee of an issue after these people left. Taking
  the name away was the alternative. Then nobody would see that the component needs someone else.
  Email addresses are only for the person and server administrators, as everywhere.

## Who gets new issues

| `assigneeType` | New issues go to |
| --- | --- |
| `COMPONENT_LEAD` | the component's lead |
| `PROJECT_LEAD` | the project's lead |
| `UNASSIGNED` | nobody |
| `PROJECT_DEFAULT` | nobody. This is the default, and a project in Gidora has no default assignee |

The app offers the first three and shows the last one as nobody.

- This counts only when an issue is created without `assignee`, or with the published
  `-1` for "automatic". `null` means nobody. An edit never assigns anyone by itself.
- With several components, the first by name whose rule gives someone **who can be assigned now**:
  active, with the permission to be assigned issues, and able to see the issue with its
  security level. If there is nobody, the issue has no assignee, and there is no error.
  An error was the alternative. It would keep people from reporting something because of a
  setting that they can't change.
- Whoever creates the issue needs no permission to assign: the project's administrators decided.
- An action of the workflow's first move comes later and wins.
- A form that requires an assignee accepts one that comes from a component. So the server now
  checks people and the security level of a new issue before the required fields.
- `isAssigneeTypeValid`, `realAssignee` and `realAssigneeType` say what happens now, without
  looking at the levels of single issues. If the rule gives nobody, the real type is `PROJECT_DEFAULT`.

## On issues

`components` is a list of `id`, `name`, `description` and `self`, by name. Leads
are left out: an issue shouldn't repeat the settings of a project.

- Writing takes IDs or names of the issue's own project, in `fields`, or in `update` with `set`,
  `add` and `remove`. Anything else is a 400, the same for a component of a hidden project.
- **A project without components doesn't have the field**, neither on forms nor on the page.
  Otherwise every team would get an empty field, and a screen that requires it would block
  projects that have none.
- The default screen gets the field after the labels. Other screens stay as they are, as with
  every new field. An administrator can add it, and require it.
- **Workflows:** no condition names a built-in field, so there is nothing to add. The action that sets a
  field leaves components out, because projects share workflows but not components.
- **History:** one entry for each component that was added or removed, with ID and name.
- Webhooks carry the field and its changes like any other.

## Search

JQL has `component` with `=`, `!=`, `IN`, `NOT IN`, `IS EMPTY` and `IS NOT EMPTY`, by name or ID.
A name finds the components of all visible projects that have it. One in a hidden
project, or in the trash, answers like an unknown name, and is never suggested. As with other lists,
an issue without components never fits `!=`. Sorting by component isn't possible.

There is a column. The simple search leaves it out: its lists are the same for all projects, and
the components of all projects together would be a long list with the same names many times.

## Deleting

`moveIssuesTo` names another component of the same project. Without it, the issues just lose this one.
The app asks if there are issues, and says how many the reader sees and that hidden ones change too.

- **Hidden issues change as well**, because the component goes away for everybody. Neither
  the answer nor an error tells of them.
- The history of each issue says what it lost and got. An issue that has the replacement
  already only loses the old one.
- **Webhooks and notifications stay silent**, as for other bulk changes.
- **Many issues:** a few statements for all issues, however many there are, and no
  reading of issues into the server except their IDs. Changing a component writes one row.
- `getComponentRelatedIssues` and `issueCount` count only issues that the caller sees.

## Locks

Whoever changes a component locks its project first (`access.Require`), and so does whoever
creates or edits an issue. So a component can't disappear while an issue gets it, and
no new lock is needed. The order of the other locks stays as it is.

## The project

- A new key changes nothing. In the trash, components can't be found, and come back with the
  project. Deleting a project for good deletes them.
- The demo has components, and a reset replaces them.

## The Jira import

Components come over by name, with the description, for the issues that have them. Leads and rules stay behind,
because Jira's answer about an issue doesn't have them, and so do components without issues.
Names that differ only in case become one. History entries about components stay behind.

## What changes

- A migration with two tables and the default screen.
- `internal/components`: what a component is, its operations and lists. It knows nothing of how
  issues are saved.
- `internal/issues/components.go`: components on issues, the default assignee and deletion.
- `internal/jql`, `internal/search`, `internal/fields`, `internal/jira`, `internal/demo`.
- `web/src/projects/ComponentsPage.vue`, and the forms, the issue page, the history and the
  columns. Choosing components uses the control for fields with several choices. `web/mock/components.ts` for the mock server.

Versions (A8) can follow the same path: a package for the thing itself, one file for
it on issues, one lookup in the search.

## Tests

- Permissions, privacy, bad input, names, leads who left, and each rule for new issues.
- Fields: create, edit, `update`, required, moves, history, hidden and foreign components.
- Deletion with and without replacement, with hidden issues, and at the same time as an edit.
- JQL and suggestions with two projects, one of them hidden, and the trash.
- The upgrade of a database with projects, issues and a changed default screen.
- The browser: the page, the form, the issue page, a column, and the usual checks.
- Time isn't tested. It was tried by hand with 20,000 issues.

## Left for later

- A default assignee of a project, which `PROJECT_DEFAULT` could then mean.
- Leads and unused components in the import.
- A list of components in `getProject`.
