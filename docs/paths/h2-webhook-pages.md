# H2: Page to manage webhooks

Issue: [#209](https://github.com/occupysaas/gidora/issues/209), part of [#40](https://github.com/occupysaas/gidora/issues/40)

- **Track:** H, Webhooks and apps
- **Size:** Medium
- **Needs:** [H1](h1-webhooks.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Server administrators add, change, test, turn off and delete webhooks.
- See the last deliveries with their answers, and send one again.
- A secret is shown once.

## Out of scope

- Webhooks of single projects.

## Code areas

- `web/src/webhooks`, new

## Decisions needed

- How long deliveries are kept, since they contain issue data.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/h2-webhook-pages.md`.
3. Work on a branch named `h2-webhook-pages`. The pull request says `Closes #209`.
