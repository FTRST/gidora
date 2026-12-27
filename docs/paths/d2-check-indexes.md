# D2: Check the indexes

Issue: [#295](https://github.com/occupysaas/gidora/issues/295), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** D, Database
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Go through the queries of the app and the links between tables, and find those that read a whole table.
- Add the indexes that help, and remove those that nothing uses.
- A check that a new link between tables has an index, or a reason for having none.
- Check that migrations of a large database lock it only briefly.

## Out of scope

- Text search, which is D3.

## Code areas

- `internal/store`
- `scripts/large`

## Decisions needed

- With how much made-up data to look. Timed runs stay optional and are started by hand.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/d2-check-indexes.md`.
3. Work on a branch named `d2-check-indexes`. The pull request says `Closes #295`.
