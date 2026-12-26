# S8: Comment and resolution during a move

Follows [fields on transitions](f6-fields-on-transitions.md). The steps are in the
[plan](../superpowers/plans/2026-12-26-comments-on-moves.md).

## Why

A team that closes an issue wants to say why, and with which outcome. Today a
move takes neither: the comment is a second step that people forget, and every
finished issue is "Done", also when nobody will do it.

**Done means:** one step saves the new status, the comment, the resolution and
the history, or nothing at all. Administrators keep the list of resolutions.

**Not here:** actions after a move (S9).

## Decision 1: where the resolution of an issue lives

Until now it wasn't stored: a finished issue was "Done". The choices, measured
with 200,000 issues, a third of them finished:

| | Upgrade | Cost |
|---|---|---|
| Column on the issue, filled for finished issues | 6.7 s, and grows with every index on issues | Simple to read |
| Column with a default, counted only while the status is finished | At once | Unfinished issues carry a value that every query must ignore |
| **Own table, one row for each resolved issue** | 0.4 s | One more join |

**An own table**, `issue_resolutions`. What is in it is what everyone sees. The
upgrade writes no issue row, so it changes no update time and no history.

The list is the table `resolutions`: ID, name, description, position and which
one is the default. "Done" keeps ID 1. New ones start at 10000. Names are unique,
ignoring case.

## Decision 2: when the resolution changes

It follows the status unless a move asks:

- Entering a finished status sets what the move sent, or else the default.
- Moving between two finished statuses keeps it, unless the move sends another.
- Leaving a finished status clears it.
- A new issue whose first status is finished gets the default.
- When an administrator changes a status's category, or a workflow change or a
  restored project gives issues another status, the same rule applies to each.

Each change is in the issue's history, with the name of that time. A move to an
unfinished status that sends a resolution gets 400, because the value would be
lost. Editing an issue still can't set the resolution.

**There is always a default.** The API description lets clients erase it with
`null`. Then finished issues would have no resolution, and "unresolved" would no
longer mean unfinished. That request gets 400.

## Decision 3: comments

The documented body is `update.comment` with one `add`. **Every move accepts it**,
also one without a screen, because the same person could add the same comment a
moment later. It needs the permission to comment, checked under the locks of the
move. Several comments, `edit` and `remove` get 400. A limited visibility did too, until
[P11](p11-private-comments.md) added it.

In the app a comment is offered in each dialog that a move opens. A move without
a dialog stays one click.

**An administrator asks for a comment through the move's screen**, as for any
field: add Comment to the screen and choose that screen for the move. Its place
on the screen is its place in the dialog, and "Required" makes the move wait for
it. The alternative was a `system:validate-field-value` rule on the move. That
would give required values two homes, and screens have the other one already.

A move that requires a comment can't be made by someone who may not comment. The
answer says so.

## Decision 4: the resolution in the dialog

Like other fields it must be on the move's screen, and otherwise gets 400. It is
offered only by moves to a finished status, so one screen can serve several moves.

- Optional: the dialog starts with the issue's resolution, or the default.
- Required: it starts empty, so that people think about it. An issue that has a
  resolution already meets the requirement, as with other fields.

Comment and Resolution on a screen matter only for moves. Forms for creating and
editing, and the issue page, ignore them.

## Decision 5: deleting a resolution

`replaceWith` is always required, as documented. The issues that had the deleted
one get the other, with an entry in their history. The replacement also becomes
the default if the deleted one was. A resolution can't replace itself, so one
always remains.

Projects in the trash that use it stop the deletion with 409, as with statuses:
nobody could tell afterwards what they had.

**Locks.** Deleting takes the workflow change lock and all projects, as workflow
changes do, and then the lock on resolutions. A move locks its project first and
takes the lock on resolutions last, shared. So a move sees either the old list or
the new one. The answer is 303 with a finished task, as for fields.

## Decision 6: notifications

One move sends each person at most one message. The first of these that they
didn't turn off counts: assigned to you, mentioned in the comment, mentioned in
the description, new status, comment. Someone who turned off status changes but
not comments still hears of the comment.

A status message doesn't refer to the comment. The table deletes messages along
with their comment, and the status change would then vanish from the inbox.

## Decision 7: Jira import

Imported finished issues keep their resolution by name. Names that Gidora lacks
are added to the list. A finished issue without one gets the default, and an
unfinished one loses its resolution. The report counts those two as before.
Issues imported earlier stay "Done". Their original is in the stored JSON.

## What changes

- **Contract:** `createResolution`, `getResolution`, `updateResolution`,
  `deleteResolution`, `setDefaultResolution` and `moveResolutions`. The list
  comes from `searchResolutions`. `getResolutions` is deprecated and stays out.
- **Server:** the two tables, `internal/resolutions`, moves, search, history,
  workflow changes, notifications and the import. Version 2 turns the text of a
  comment in a move into a document.
- **Web:** comment and resolution in the move dialog, both on the Screens page, a
  Resolutions page for administrators, and the resolution on the issue page and
  in its history.
- **JQL:** `resolution` compares the stored value and sorts in list order.

## Tests

Server: both saved or none, no permission to comment, a refused move leaves no
comment, required values, resolution set, kept and cleared, category changes,
deleting with a replacement also during moves, JQL, notifications, import and the
upgrade. Browser: the dialog from the issue and the board, the Resolutions page,
and three languages at 320 pixels with axe.

## Left for later

- Changing the resolution without a move.
- Different resolutions for each project or issue type.
- `resolutiondate`.
