# S7 More rules for who can make a move

[Issue 134](https://github.com/occupysaas/gidora/issues/134) · [Plan](../superpowers/plans/2026-12-26-more-move-rules.md)

## Why

[S5](s5-transition-rules.md) limits a move to roles, the assignee and the
reporter, and matching one of them is enough. Some teams want one named person
or a group to approve, or a reviewer who is also the assignee. And nobody sees
why a move is missing.

## Decisions

**The documented tree.** The public API description has groups with `ALL` or
`ANY`, which hold rules and more groups. Its rule
`system:restrict-issue-transition` names account IDs, `allow-assignee`,
`allow-reporter`, role IDs, group IDs and permission keys. Matching one name in
a rule is enough. So everything the brief asks for has a documented form. The
description says that account IDs only work in team-managed projects. Gidora has
no such kinds of project and accepts them everywhere.

**Refuse what isn't enforced.** Other rules, the three parameters about custom
fields, unknown keys, empty groups inside a tree, a rule that names nobody, and
names that don't exist get 400 that says what is wrong. An empty group at the
top still means no condition, as in S5. `conditions` in other letter case is
refused too, because Go's JSON reader would accept it next to the real one.

**Limits:** 3 levels of groups and 50 names in one move. Each rule names at least
one, so this limits rules and groups as well. A tree within them can be read by a
person. Moves that are already stored keep working if they have more, and only
have to shrink when the workflow is saved.

**Permissions are the ones a scheme can grant.** They count for this issue, so
grants to its reporter or assignee count too. Global permissions, and changing
the reporter, are refused, because no scheme grants them.

**Administrators have no exception**, as in S5. A server administrator does have
nearly every permission in every project, so a rule that asks for one lets them
through. That is what the permission says, not an exception.

**One evaluator in Go,** in `internal/rules`. One query reads the issue, the
moves and everything about the person in one snapshot: active, administrator,
roles, groups and permissions. The same answer decides what is offered, what
works, and what is explained. SQL for a tree of any depth would be hard to read,
and explaining needs the parts that fail. Anything the evaluator doesn't know,
in a rule or an operation, lets nobody through.

**No migration.** S5 stored the same shape, with one rule. It means the same now.

**Groups are protected like roles.** Deleting a group that a move names gets 409
with the names of the workflows. Dropping the name could open a move that
combines rules, and leaving it would hide why nobody gets through. Saving a
workflow locks groups and then roles, after projects and workflows. Deletion
locks the group before it looks for workflows, so one always sees the other.

**A change waits for groups that only a move names.** Until now it locked the
person's groups if the project, its permission scheme or its security scheme
names them. Now the workflow counts too. Otherwise someone could leave a group
and still finish a move with it. The project's lock keeps the workflow the same
from then on. The order of locks stays.

**People can only be deactivated.** A deactivated person never passes, and can
stay in a rule. The editor marks them.

**Reasons are an operation of our own,**
`GET /rest/gidora/1/issue/{issueIdOrKey}/unavailable-moves`. The documented list
stays as it was, also with `includeUnavailableTransitions`. Each move comes with
what is still needed: a list in which every entry must be met, by any of its
choices. A choice is a role, a group, a permission, the assignee, the reporter,
someone chosen by name, or `other`.

**What a reason reveals.** Everyone who is signed in can already list the names of
all roles and groups, so it names those. It never says who was chosen by name, or how
many. It leaves out rules that the person meets. Alternatives that each need
several things can't be said in this form and become `other`. Someone who can't
change the status at all gets an empty list, and today's text.

**The issue page asks for reasons when the status is opened for editing.** Asking
on every visit would cost a request that most people don't need.

**The editor has one list of rules** with "any of these" or "all of these", and
adds one name at a time. Several names in a rule from the API are the same as
several rules under "any", so they become single entries there. Under "all" they
stay one entry. Nested groups are shown in words and can be kept or removed. A
move whose rules nobody touched is sent back unchanged. Apply refuses while a
chosen rule hasn't been added, because losing it could leave the move open.

## What changes

`internal/rules`, the checks in `internal/workflows` and `internal/issues`, the
lock in `internal/access`, deleting roles and groups, the new operation, the mock
server, the move dialog, the summary in the workflow editor, and a list below the
status on the issue page. The board already offers only moves that work.

## Tests

Each kind of rule for someone who passes and someone who doesn't, all and any,
nesting, everything that is refused, limits, deleted groups, deactivated people, a
group lost during a move, a stored rule that is unknown, and what reasons reveal.
The editor and the issue page in the browser, in three languages.

## Left for later

Conditions on field values and people named in custom fields. Editing nested groups
in the web app. Reasons on the board. A list of the moves that name a person.
