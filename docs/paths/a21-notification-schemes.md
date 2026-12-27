# A21: Who hears of what, for each project

Issue: [#230](https://github.com/occupysaas/gidora/issues/230), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The documented notification schemes: for each event, tell the assignee, the reporter, watchers, a role, a group or a person.
- People's own settings still win: nobody gets more than they chose.
- Send a message about an issue to chosen people. Those who can't see it get nothing.

## Out of scope

- Changing the text of messages.

## Code areas

- `internal/notifications`
- `web/src/projects`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getEvents`, `notify`, `getNotificationSchemes`, `createNotificationScheme`, `getNotificationSchemeToProjectMappings`, `getNotificationScheme`, `updateNotificationScheme`, `addNotifications`, `deleteNotificationScheme`, `removeNotificationFromNotificationScheme`, `getNotificationSchemeForProject`

## Decisions needed

- What the usual scheme is, so that nothing changes for existing servers.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a21-notification-schemes.md`.
3. Work on a branch named `a21-notification-schemes`. The pull request says `Closes #230`.
