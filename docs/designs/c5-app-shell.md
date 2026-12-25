# C5: App shell and shared form components

Issue: [#5](https://github.com/occupysaas/gidora/issues/5)

## Decisions

**Style.** The maintainer chose the look of zeroauthy and salescompel: red,
black, white and green, light and dark themes, and Glacial Indifference. The
rules are in [docs/ui-ux.md](../ui-ux.md).

**Alignment comes from the grid.** `FormRow` gives every item the same three
lines, using CSS subgrid: label, control, message. The sibling projects aligned
rows by hand, which broke when a label wrapped or an error appeared. Browser
tests measure the positions in English, German and Hebrew, on a phone and a
desktop, with and without errors.

**A small check instead of ESLint.** `typescript-eslint` supports TypeScript
below 6.1 only, and Gidora uses 7.1. `web/scripts/check-ui.mjs` covers the rules
that matter here. Look at ESLint again when it supports 7.1.

**No component library.** The browser's own `<dialog>` handles focus and
inertness, and the menu is small.

**Planned pages are in the navigation** with a note that they aren't built yet,
so that the layout can be judged now. Each track replaces its own page.

## Left for later

- Sign-in and the user menu: C3.
- Hiding the sidebar on a desktop: decide after feedback on the board.
