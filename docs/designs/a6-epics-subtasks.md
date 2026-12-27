# A6 Epics and sub-tasks

[Issue 215](https://github.com/occupysaas/gidora/issues/215) · [Plan](../superpowers/plans/2026-12-26-epics-subtasks.md)

## Why

A goal takes many issues, and an issue takes many steps. Teams need to see which
issues work towards a goal, and to divide an issue without losing sight of the whole.

**Not here:** more than three levels, colors of epics, progress reports, parents in
the import.

## Levels

| Level | Type | Parent |
| --- | --- | --- |
| 1 | Epic | none |
| 0 | Task, Bug, Story and all others | an epic, or none |
| -1 | Sub-task | an issue of level 0, always |

The level belongs to the issue type. An administrator chooses it when adding a type,
and it stays. The published operation for changing a type has no field for it. If it
could change, every issue of the type could end up with a parent that doesn't fit.

**Existing projects keep their types.** The upgrade adds the types Epic (4) and
Sub-task (5) to the default scheme, and gives projects that used this scheme a copy
of it as it was, named "Without epics and sub-tasks". An administrator turns them on
by choosing the default scheme on the project page, or by adding the two types to the
copy. Adding them to every project was the alternative. It would have changed the
form for new issues of teams that never asked. If another type has one of the names
already, the new one is called "Epic 2".

A scheme needs a type that isn't for sub-tasks, and the default type can't be one,
because new issues start with it.

## Parents

**One column**, `issues.parent_id`. `internal/issues/parents.go` is the only place
that sets it and checks the levels. A type can only be replaced by one of the same
level, so replacing it for many issues at once changes no parent.

**In one project.** A board, a backlog, its order and the lock behind them belong to
one project. An epic with issues of several projects would need answers for all of
them, and would show people that another project exists. Issue links work across
projects. This can be widened later without changing data.

**Changing the type** to another level drops the old parent, because it no longer
fits. A new sub-task needs a parent in the same request. An issue with children can't
change its level.

**Deleting** an issue with sub-tasks needs `deleteSubtasks=true`, as published, and
the permission to delete each of them. Issues of a deleted epic stay, without a
parent. There is no entry in their history, because nobody could see what it names.

**Closing** a parent changes no child. The page says how many sub-tasks are finished.
Closing them too would record work as done that nobody did.

## Hidden parents and children

People see a parent or child only if they can see that issue. Everywhere else it
doesn't exist: in fields, counts, searches (`parent is empty` finds the child),
history and webhooks. Requests that would be refused because of a hidden issue
would tell of it, so they go through:

- Changing the level or deleting the parent leaves hidden children behind without a
  parent. Nothing is lost, and their history says what happened. Such a sub-task can
  be edited, and given a new parent.
- Setting a parent replaces a hidden one.

A sub-task without a visible parent tells only that there may be a hidden one. The
history has one entry for the old parent and one for the new, each with the ID of the
issue it names, so each is left out by itself, like entries about links. Only the
child has them.

A new sub-task gets the security level of its parent unless the request chooses
another one. Later changes of the parent's level don't reach it: each issue has its
own level, and people would lose sight of an issue without warning.

## Boards, backlog and sprints

A sub-task is always where its parent is: in the same sprint, in the backlog or on
the board. Two triggers in the database keep that true, because five places move
issues. There is no entry in the history of the sub-task for it.

- The board shows sub-tasks as cards with the key of their parent. Column counts and
  limits count cards, so they count sub-tasks.
- The backlog and lists of sprints leave sub-tasks out, and so do their counts and
  sums of estimates. People plan with the parent.
- A sub-task can't be ranked or moved by itself. It follows its parent in the
  order, and other issues go before or after the whole family.
- When a sprint closes, a sub-task goes with its parent. A finished one of an
  unfinished parent moves on with it.
- Epics are cards like others. A board's filter can leave them out.

## API

- `parent` when creating, editing and reading; `subtasks` when reading. `parent` takes
  an ID or key. `null`, `{}` and `{"none": true}` remove it. It needs the permission
  to edit, also together with an assignee.
- `subtasks` holds sub-tasks only. The issues of an epic can be many, so they
  come from `parent = KEY` or the operation for epics.
- `hierarchyLevel` and `subtask` on types.
- Built: `getHierarchy`, `getEpics`, `getEpic`, `getIssuesForEpicJSIS`,
  `moveIssuesToEpic`, `removeIssuesFromEpic`.
- Left out: `partiallyUpdateEpic` (it sets a name, color and done flag that Gidora
  doesn't store), `rankEpics` (`rankIssues` does it), and the operations for issues
  without an epic or of an epic on one board, which searches answer.

**JQL:** `parent` with `=`, `!=`, `IN`, `NOT IN`, `IS EMPTY` and `IS NOT EMPTY`. As for
other fields, an issue without a parent never fits `!=`. The published
descriptions name neither a field for the level nor "Epic Link", so neither exists.

**Locks:** a parent is in the same project, and whoever changes an issue has locked
its project, so no new lock is needed.

**Speed:** a list reads all parents in one query and all sub-tasks in another, and
only if someone asked for these fields.

## Web app

- The issue page shows the parent, can choose another, lists the children with their
  status, and adds one with its title only.
- The form for new issues asks for the parent if the type can have one.
- Cards on the board and in the backlog show the epic, or the parent of a sub-task.
- Searches have a column and a suggestion for the parent.
- The page for issue types shows the level and asks for it when adding a type.

## The Jira import

It still leaves parents out, and keeps them in the original data of each issue. It
now matches the type Epic by name. A type with the name of a sub-task type becomes
Task with a label as before, because a sub-task without a parent isn't allowed.

Later it can map parents in a last step, once all issues of a project are there: read
the key of the parent from the original data, find it by number, and set it if it is
in the same project and the levels fit. Only then can types for sub-tasks be kept.
That needs its own findings in the preview, so it isn't part of this item.

## What changes

- A migration with `issue_types.level`, `issues.parent_id`, two triggers and the types.
- `internal/issues/parents.go`, `internal/boards/epics.go`, and smaller changes in
  `internal/issuetypes`, `internal/jql` and `internal/search`.
- `web/src/issues/IssueParent.vue`, `IssueChildren.vue`, `ParentPicker.vue`, `levels.ts`, and
  `IssueRow.vue`, which links between issues use too.
- `web/mock/parents.ts` for the mock server.

## Tests

- Levels, each wrong parent, changes of type, and deletion with and without consent.
- Hidden parents and children in fields, history, counts, JQL, refusals and epics.
- Place and order: sprints, backlog, completion, ranking, a new parent.
- The upgrade of a database with projects and a type called Epic.
- The browser: add, choose, remove, the tags, and the usual checks.

## Left for later

- Parents from other projects, and parents in the import.
- A page for epics with their progress.
- A delete button on the issue page. Deleting is still only in the API.
