# B5: Manage sprints in the web app

Issue: [#161](https://github.com/occupysaas/gidora/issues/161), left open by [#13](https://github.com/occupysaas/gidora/issues/13)

- **Track:** B, Boards
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- See closed sprints with their issues.
- Rename and delete sprints, and change the order of future ones.
- A team that starts using sprints can leave its finished issues out of the backlog.

## Out of scope

- Sprint reports (#37).

## Code areas

- `internal/boards`
- `web/src/boards`

## Decisions needed

- Who can delete a closed sprint, since that changes what it recorded.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/b5-manage-sprints.md`.
3. Work on a branch named `b5-manage-sprints`. The pull request says `Closes #161`.
