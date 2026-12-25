# B4: Sprints

Issue: [#13](https://github.com/occupysaas/gidora/issues/13)

- **Track:** B, Boards
- **Size:** Large
- **Needs:** [B3](b3-backlog.md)
- **Notes:** after 0.1.0

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Create, start and complete sprints, in the API and on the backlog.
- What happens to unfinished issues when a sprint ends.

## Out of scope

- Sprint reports.

## Code areas

- `internal/boards`
- `web/src/boards`
- migrations

## Decisions needed

- Whether more than one sprint can run at once.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/b4-sprints.md`.
3. Work on a branch named `b4-sprints`. The pull request says `Closes #13`.
