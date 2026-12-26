# N2: Notifications in the server

Issue: [#85](https://github.com/occupysaas/gidora/issues/85), part of [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Large
- **Needs:** [N1](n1-watching.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- When an issue is assigned, changes status or gets a comment, the people concerned get a notification, and nobody gets one for their own change.
- It is saved together with the change, so none gets lost or is sent for a change that failed.
- Operations of Gidora's own to list them and mark them as read.
- Access is checked again when a notification is read or sent, so that someone who lost access learns nothing.

## Out of scope

- Showing them (N3).
- Email (N5).

## Code areas

- `internal/notifications`, `internal/issues`, `internal/comments`
- `api/overlay.json`
- migrations

## Decisions needed

- Which events count.
- How several changes in a short time are combined.
- How long they are kept.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n2-notification-events.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `n2-notification-events`. The pull request says `Closes #85`.
