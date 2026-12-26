# F6 Fields during a status change

[Issue 83](https://github.com/occupysaas/gidora/issues/83) · [Plan](../superpowers/plans/2026-12-26-fields-on-transitions.md)

## Why

A team can ask for a reason when shipping without demanding it on every edit.

## Decisions

Store one screen rule with the move. Reuse the ordered entries marked Edit
and their required flags. The fixed project, type and summary header belongs
to ordinary issue forms. Including it would grant unrelated edits to someone
who may only move issues. Omission keeps a move's screen by ID. Explicit
null clears it. Starting an issue and administrative remaps skip screens
on moves.

Take the shared screen revision lock after projects, workflows and roles.
Deletion checks workflow names under the exclusive revision lock. A foreign
key would need another copy of the moves.

Check conditions against the locked original issue. Check required fields
against the result, including unchanged values. Keep assignment and reporter
permissions. Reuse the edit transaction so a bad choice rolls back the whole
change and the history and notifications describe one event.

## What changes

The workflow editor lists screens beside the condition. Expand the offered
moves for field metadata. The issue page and board reuse the edit dialog,
sending only changes. Pause the board queue at a screen, restore the card
and keep the destination and rank anchor. Cancelling returns focus and
announces no change. Saving resumes ranking. Ranking remains a separate
request so its failure can still leave a saved status.

## Tests

Check hidden projects, restricted roles, invalid screens, deletion races,
existing and cleared values, one history entry, cancellation, focus, position,
translations and narrow layouts.

## Left for later

Comments, resolution fields and actions after a move.
