# K2: Review who can see and change what

Issue: [#304](https://github.com/occupysaas/gidora/issues/304), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** K, Security
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Go through every operation as a stranger, a member, a project administrator and a program, and check it against its permission.
- Hidden things answer like missing ones, also in search, reports, history, notifications and webhooks.
- Every problem found gets a ticket with the label security, or a fix with a test.

## Out of scope

- New permissions.

## Code areas

- `internal/access`
- `internal/server`

## Decisions needed

- Which of these checks can run for every new operation by themselves.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/k2-review-access.md`.
3. Work on a branch named `k2-review-access`. The pull request says `Closes #304`.
