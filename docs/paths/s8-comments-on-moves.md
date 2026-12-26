# S8: Comment and resolution during a move

Issue: [#135](https://github.com/occupysaas/gidora/issues/135), left open by [#33](https://github.com/occupysaas/gidora/issues/33)

- **Track:** S, Statuses and workflows
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A move can ask for a comment. The comment and the new status are saved together.
- Administrators define resolutions, and a move can ask for one.

## Out of scope

- Actions after a move (S9).

## Code areas

- `internal/issues`, `internal/metadata`
- `web/src/issues`, `web/src/boards`

## Decisions needed

- What happens to the resolution of issues that are already done.
- Whether a resolution still follows from the status when a move doesn't ask.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/s8-comments-on-moves.md`.
3. Work on a branch named `s8-comments-on-moves`. The pull request says `Closes #135`.
