# P12: Search by group with membersOf()

Issue: [#144](https://github.com/occupysaas/gidora/issues/144), left open by [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- `assignee in membersOf("team")` and the same for the other fields with people.
- Someone who may not see who is in a group learns nothing from the results or errors.

## Out of scope

- Groups inside groups.

## Code areas

- `internal/jql`, `internal/search`

## Decisions needed

- Who may use it with which groups.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p12-members-in-search.md`.
3. Work on a branch named `p12-members-in-search`. The pull request says `Closes #144`.
