# H1: Webhooks in the server

Issue: [#207](https://github.com/occupysaas/gidora/issues/207), part of [#40](https://github.com/occupysaas/gidora/issues/40)

- **Track:** H, Webhooks and apps
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Tell other systems about issues, comments, sprints and projects, in the documented format.
- Limit a webhook with a JQL query and by kind of event.
- Signed, sent after the change, repeated when it fails, and never holding up the person who made the change.
- Requests can't be used to reach the server's own network unless an administrator allows it.

## Out of scope

- A page for webhooks (H2).
- Webhooks that apps register (H4).

## Code areas

- `internal/webhooks`, new
- migrations

## Decisions needed

- Whose view of an issue is sent.
- What happens to events while a receiver is down for days.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/h1-webhooks.md`.
3. Work on a branch named `h1-webhooks`. The pull request says `Closes #207`.
