# I5: Keyboard and screen-reader pass

Issue: [#27](https://github.com/occupysaas/gidora/issues/27)

- **Track:** I, Languages and accessibility
- **Size:** Medium
- **Needs:** [C5](c5-app-shell.md)
- **Notes:** independent

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Check the shell and shared components by keyboard and screen reader, at 200% zoom, and for contrast in both themes.
- Automated accessibility checks in the browser tests.
- Fixes for the shared components, and an issue for each problem elsewhere.

## Out of scope

- Pages that haven't merged yet.

## Code areas

- `web/src/ui`, `web/src/app`
- browser tests

## Decisions needed

- Which screen readers and browsers to support.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/i5-accessibility-pass.md`.
3. Work on a branch named `i5-accessibility-pass`. The pull request says `Closes #27`.
