# U2: Search for a person or thing instead of entering its ID

Issue: [#291](https://github.com/occupysaas/gidora/issues/291), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** U, Interface
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- No field asks for an ID. Adding someone to a project still does today.
- One control that searches while typing, for people, groups, projects, issues and filters, used wherever one of many is chosen.
- Long drop-downs use it too. Works with the keyboard, a screen reader and on a phone.

## Out of scope

- Short, fixed lists. They stay drop-downs.

## Code areas

- `web/src/ui`
- `web/src/projects`
- `web/src/people`

## Decisions needed

- From how many entries on a list needs a search.
- How the person who searches learns about people whose names they may not see.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/u2-search-to-choose.md`.
3. Work on a branch named `u2-search-to-choose`. The pull request says `Closes #291`.
