# H4: Webhooks that programs register

Issue: [#211](https://github.com/occupysaas/gidora/issues/211), part of [#40](https://github.com/occupysaas/gidora/issues/40)

- **Track:** H, Webhooks and apps
- **Size:** Medium
- **Needs:** [H1](h1-webhooks.md), [H3](h3-oauth-apps.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The documented operations with which a program registers, lists, renews and deletes its own webhooks.
- They end when the person or an administrator takes the program's access away.

## Out of scope

- Programs that run inside Gidora.

## Code areas

- `internal/webhooks`

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`deleteWebhookById`, `getDynamicWebhooksForApp`, `registerDynamicWebhooks`, `getFailedWebhooks`, `refreshWebhooks`

## Decisions needed

- How many a program can have, and how long they last.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/h4-app-webhooks.md`.
3. Work on a branch named `h4-app-webhooks`. The pull request says `Closes #211`.
