# P11: Comments for a role or group only

Issue: [#143](https://github.com/occupysaas/gidora/issues/143), left open by [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Limit a comment to a role or group, as the API documents with `visibility`.
- A hidden comment appears nowhere: not in lists, counts, search, history, notifications or email. Tests cover each.

## Out of scope

- Hiding single fields.

## Code areas

- `internal/comments`, `internal/access`
- `web/src/issues`
- migrations

## Decisions needed

- Whether someone can choose a role or group that they aren't in themselves.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p11-private-comments.md`.
3. Work on a branch named `p11-private-comments`. The pull request says `Closes #143`.
