# M4: Rules that send email or web requests

Issue: [#208](https://github.com/occupysaas/gidora/issues/208), part of [#38](https://github.com/occupysaas/gidora/issues/38)

- **Track:** M, Automation
- **Size:** Medium
- **Needs:** [M1](m1-automation-rules.md), [H1](h1-webhooks.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A rule can tell people by email or in the app, and send a request to another system.
- Nobody hears of an issue that they can't see.
- Requests follow the same safety rules as webhooks.

## Out of scope

- Messages for single chat products.

## Code areas

- `internal/automation`, `internal/notifications`, `internal/webhooks`

## Decisions needed

- Which parts of an issue a message may contain.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/m4-rule-messages.md`.
3. Work on a branch named `m4-rule-messages`. The pull request says `Closes #208`.
