# C5: App shell and shared form components

Issue: [#5](https://github.com/occupysaas/gidora/issues/5)

- **Track:** C, Core
- **Size:** Large
- **Needs:** [C2](c2-api-contract.md)
- **Notes:** maintainer-only, independent

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Navigation, header, language menu, light and dark themes, and phone layout, on mock data.
- One shared form row with separate lines for label, control and message, so a button always sits level with its input.
- A lint rule that blocks hand-aligned form rows.
- Browser tests that measure input and button positions at phone and desktop widths, in German and Hebrew, with and without errors showing.
- Shared button, input, select, dialog, spinner and empty-state components.
- `docs/ui-ux.md`, the interface rules, starting from salescompel's guide.

## Out of scope

- Product pages.

## Code areas

- `web/src/app`, `web/src/ui`
- `docs/ui-ux.md`

## Decisions needed

- Gidora's own visual style. It must not imitate Jira's.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/c5-app-shell.md`.
3. Work on a branch named `c5-app-shell`. The pull request says `Closes #5`.
