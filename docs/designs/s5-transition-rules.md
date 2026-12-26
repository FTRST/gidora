# S5 Rules for status changes

Issue [#74](https://github.com/occupysaas/gidora/issues/74) · [Plan](../superpowers/plans/2026-12-26-transition-rules.md)

## Why

Some moves are a decision, such as approving or releasing. Until now everyone
who may change a status could make every move that the workflow has.

## Decisions

**One kind of condition: who may make the move.** It names project roles, the
assignee and the reporter, and matching one of them is enough. This covers most
approvals. Naming nobody means everyone, as before. People still need the
permission to change a status. Roles through groups count.

**No exception for administrators** of the project or the server. What the
editor shows is what happens. Someone who may change the workflow can remove the
condition, and that is a visible change.

**The documented shape, and only what is enforced.** A condition is one
`system:restrict-issue-transition` rule with `roleIds` and `accountIds`, where
the latter has only `allow-assignee` and `allow-reporter`. Anything else gets
400: other rules, several rules, nested groups, other parameters, or a rule that
names nobody. Dropping them would allow more than the administrator meant.
Creating an issue isn't a move, so the initial transition can't have a condition.

**Conditions stay in the JSON of the moves.** They are read and replaced with the
workflow, so there is no migration. A table with foreign keys would protect roles
by itself, but would need to be kept in step with the JSON.

**One query decides.** `available` in `internal/issues` answers both GET and POST.
A POST runs it under the locks on the project, the person's groups and roles,
the workflow and the issue. A refused move answers like one that doesn't exist.
Someone without the permission gets an empty list, as documented. Ranking and the
backlog don't change a status. When a workflow changes, moving issues out of
removed statuses is administration and skips conditions.

**A role that a condition names can't be deleted**, even with a replacement.
Replacing it in the condition could let other people make the move. The answer is
409 with the names of the workflows. Saving a workflow locks the roles after the
projects and workflows. Deletion locks the role before it looks for workflows, so
one of the two always sees the other.

## What changes

Check boxes in the details of a move, part of the same draft, and a line in the
editor for moves that not everyone can make. The board and the issue page say
when the workflow doesn't allow the person a move. Copies keep their conditions.

## Tests

Assignee, reporter, roles, groups, administrators, missing permission, outsiders,
everything that is refused, removed statuses, and deleting a role while a workflow
that names it is saved. The editor with the keyboard, in three languages.

## Left for later

Single people, groups and permissions in a condition, several conditions, fields
during a move (F6) and actions after one. Members can't see why a move is missing.
The board's Move dialog still lists every status and says no afterwards.
