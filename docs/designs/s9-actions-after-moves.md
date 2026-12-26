# S9: Actions after a move

Follows [rules for moves](s7-more-move-rules.md) and
[comments and resolutions on moves](s8-comments-on-moves.md). The steps are in the
[plan](../superpowers/plans/2026-12-26-actions-after-moves.md).

## Why

"In review" goes to Mei, and "To do" belongs to nobody again. "Done" gets the
label `released`. Teams do such steps by hand after each move, and forget them.

**Done means:** a server administrator lists what a move does. Whoever makes the
move, on the issue page, on the board or through the API, gets the new status and
those changes in one step, or nothing at all.

## Decision 1: two kinds of actions

A move of a workflow has a list `actions`, as published. Each has `ruleKey` and
`parameters`, which are all text. Two rules cover the cases above:

| Rule | Parameters |
|---|---|
| `system:change-assignee` | `type`: `to-selected-user` with `accountId`, `to-current-user`, `to-unassigned`, `to-default-user` |
| `system:update-field` | `field`, `mode` (`replace` or `append`), `value` |

Everything else gets 400, as do unknown parameters: an action that silently does
nothing is worse than one that is refused. `to-default-user` assigns nobody, which
is what the default assignee means everywhere in Gidora. A move has at most 20.

## Decision 2: fields and how their values are written

A `value` is always text, so each kind needs one unambiguous form.

| Field | Value | Append |
|---|---|---|
| `labels` | Labels with spaces between them. A label can have a comma but no space | Yes |
| `priority` | ID | |
| `duedate`, date fields | `2027-01-31` | |
| `summary`, short text | The text | Yes, after a space |
| `description`, long text | Plain text. Blank lines separate paragraphs | Yes, as new paragraphs |
| Number | A decimal, such as `2.5` | |
| Date and time | As in the API, with an offset | |
| Choice, several choices | IDs, with commas | Several only |
| Person, several people | Account IDs, with commas | Several only |

An empty value with `replace` clears the field. Summary and priority can't be
empty. JSON inside the text would be the alternative for long text. It would allow
formatting, but people and other clients couldn't read or write it.

Left out: status, project, type, security level, resolution (S8), sprint and
reporter. The first four change what an issue is or who sees it, and the sprint has
its own permission. The reporter says who asked, which a move doesn't change.
`assignee` has its own rule.

## Decision 3: when and in whose name

In the transaction of the move, after what the person entered in the dialog, in
the order of the list. **An action wins over the dialog.** The editor says so.

- The mover needs no permission for what an action changes, and forms don't
  matter. The administrator decided it. The dialog is still judged first and by
  the usual rules, so a field that the screen requires must be filled in even if an
  action replaces it.
- The history has one entry in the mover's name with the status and everything else.
- Notifications follow the same rules as for any change: one for each person, and
  only for people who can see the issue afterwards.
- An action can end the mover's own access, as assigning someone else can today.

**Creating an issue is the first move**, and its actions run too. The published
description allows them there, and "new bugs go to Mei" is a common wish. A new
issue has no history, so they show as its first values. An assignment that would
hide the new issue from its creator is skipped.

They don't run when a workflow change maps statuses, a project is restored or an
import sets a status. Nobody made a move then.

## Decision 4: settings that have become stale

The person was deactivated or left the project, a field is in the trash, a choice
was disabled, or a text would become too long. Refusing the move would stop the
work of people who can't repair the workflow. So **the action does nothing, and
the move goes on**. In a list, only what no longer fits is left out, and if nothing
is left the field stays as it is.

One rule is absolute: **nobody becomes the assignee who can't be assigned in the
project or couldn't see the issue afterwards.**

## Decision 5: what is checked when saving

Rules, parameters, modes and the form of each value, and that the field, choice,
priority and person exist. The answer is 400 and names the move. Fields in the
trash, disabled choices and deactivated people are accepted. Otherwise an old
action would keep an administrator from saving any other change. The editor marks them.

Like conditions, `actions` that are left out mean none.

## Decision 6: deleting what an action names

As for groups and roles in rules: deleting a field or a choice for good gets 409
with the names of the workflows. Moving a field to the trash works, and restoring
it brings the action back. Priorities and people can't be deleted.

Saving a workflow locks the fields that it names, after the screens. Deleting a
choice locks its field before it looks at the workflows, so one waits for the other.

## Decision 7: permissions that come with an action

[Permission schemes](p9-scheme-choices.md) can grant permissions to the assignee or
to people in a field, and security levels to the assignee. An action that fills
these grants them, exactly like the same edit by hand. The editor says that people
may gain access to issues.

## Decision 8: in the app

The dialog of a move gets the section "Afterwards". It lists the actions in words,
with buttons to move each up or down, change or remove it. The form below adds one
or changes the chosen one. The workflow page shows them under each move.

The board reads a card again after a move, so it shows the new assignee, priority
and estimate.

**The dialog that people see while moving doesn't announce the actions.** Only
administrators can read workflows, and an action can name a person. The published
answer has no place for it either. The issue and its history show the result.

## What changes

- `internal/rules/actions.go`: reads the list. `internal/workflows` checks the names.
- `internal/issues/actions.go`: applies it, for moves and new issues.
- `internal/fields`: refuses to delete what an action names.
- The mock server, the workflow editor, the board. No migration: moves are stored
  as JSON, and those without actions work as before.

## Tests

- Server: every kind of value, append, order, stale settings, visibility after the
  action, history, notifications, new issues, bad input, deletion, and a move that
  waits for a workflow being saved.
- Browser: build actions by keyboard and see them on the issue and the board, three
  languages at 320 px with accessibility checks.

## Left for later

- Copying values between fields, webhooks and other rules.
- Formatting and mentions in the text of an action.
- Announcing actions before a move.
