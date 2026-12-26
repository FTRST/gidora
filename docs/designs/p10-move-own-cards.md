# P10 Move your own cards on the board

[Issue 142](https://github.com/occupysaas/gidora/issues/142) · [Plan](../superpowers/plans/2026-12-26-move-own-cards.md)

## Why

The issue page accepts a grant on one issue. The board used to require both
transition and scheduling permissions for the whole project.

## Decisions

Add optional string IDs in `transitionIssueIds` to Gidora's columns read.
The board already asks for project permissions. Omit the list for a project
grant or a server administrator. An absent list grants nothing by itself.
Asking for each card would cost up to 1,000 extra requests.

Use the same visible rows as the counts, including the active sprint rule.
Expect PostgreSQL to check project access once and hash matching IDs from
`issue_permissions` for this project, account and permission. Membership
keeps a card with two grants from counting twice. This plan is an expectation,
without measurements. Reading the view also covers new kinds of holder.

Keep the server's rules. A board card needs transition permission. Scheduling
alone still works on the backlog page. Without scheduling, offer only workflow
destinations, ignore drops in the same column and keep the card's project
rank. Transition and rank already have separate requests. Sending both would
turn a successful move into a misleading warning.

Check the workflow when choosing a destination and again when saving queued
moves. Keep the saved status if only ranking fails. Restore a refused move,
announce why and refresh grants without replacing the queue. Refresh after
a transition screen too, since it can change who has access.

## What changes

The columns response, mock and board controls change. Reuse the translated
Move dialog and messages. No new route, permission, migration or backlog rule.

## Tests

Check overlapping grants, private work, sprints, rank refusal, reassignment,
mouse, touch, keyboard, focus and narrow screens in three languages.

## Left for later

Live updates from other people. The server checks each write under lock.
