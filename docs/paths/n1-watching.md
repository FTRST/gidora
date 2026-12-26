# N1: Watching issues

Issue: [#84](https://github.com/occupysaas/gidora/issues/84), part of [#36](https://github.com/occupysaas/gidora/issues/36)

- **Track:** N, Notifications
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- People can watch an issue and stop, on the issue page and through the documented operations.
- Reporting, being assigned or commenting starts watching, unless someone turns that off.
- JQL finds the issues you watch with `watcher = currentUser()`.

## Out of scope

- Sending anything (N2).

## Code areas

- `internal/issues`, `internal/jql`, `internal/search`
- `web/src/issues`
- migrations

## Decisions needed

- Who can see and change the list of watchers.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/n1-watching.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `n1-watching`. The pull request says `Closes #84`.
