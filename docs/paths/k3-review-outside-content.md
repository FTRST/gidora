# K3: Review content that comes from outside

Issue: [#305](https://github.com/occupysaas/gidora/issues/305), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** K, Security
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Files, pictures, ZIP lists, rich text, JQL, imports, sign-in providers, webhooks and what programs send.
- Requests that the server makes itself can only reach the addresses they should.
- Limits on size, time and memory hold, and hostile input never causes a server error.
- Automatic tests with random input for the parts that read foreign formats.

## Out of scope

- Load tests against other people’s servers.

## Code areas

- `internal/attachments`
- `internal/jira`
- `internal/webhooks`
- `internal/jql`

## Decisions needed

- Which parts get tests with random input, and how long they run.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/k3-review-outside-content.md`.
3. Work on a branch named `k3-review-outside-content`. The pull request says `Closes #305`.
