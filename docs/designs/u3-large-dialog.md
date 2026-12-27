# U3: A large dialog with tabs

Issue [#292](https://github.com/occupysaas/gidora/issues/292) · [Plan](../superpowers/plans/2026-12-27-large-dialog.md)

## Why

Some things have more settings than a normal dialog can show. They need tabs,
more room and a way to open another dialog without losing the place. U4 will
move pages into such dialogs.

## Decisions

**One dialog component.** `AppDialog` gets `large` beside `wide`, and optional
`tabs`. A second component would need its own copy of the rules for focus,
Escape and unsaved changes, and the copies would drift apart.

**Size.** On a desktop the large dialog has a fixed height, up to 48rem, so it
doesn't jump when the tab changes. In a window narrower than 640 pixels it fills
the screen, edge to edge: a margin would only take room from the fields. The
title, the X and the tabs stay in view while the content scrolls. In a very low
window the whole dialog scrolls, as others do. It also does when many wrapped
tabs would leave the content less than 10rem.

**The X** is at the end of the title: top right, and top left in Hebrew.

**No address.** An open dialog doesn't change the address here. Whether a link
should open it depends on the page, so U4 decides for each.

**Tabs.** `TabList`, `TabPanel` and `useTabs` in `web/src/ui` hold what was in
`ScreenTabs`, which now uses them too. The arrow keys, mirrored in Hebrew, and
Home and End open a tab at once, since all content is already there. Only the
active tab is in the tab order. Tabs wrap, because a strip that scrolls sideways
hides some of them. Separate panels, not a slot per tab in the dialog, let one
form span all tabs, so Enter and Save work as in any dialog.

- Panels stay mounted, so nothing typed is lost.
- Tabs don't look like buttons, which are for actions. They stand on one line, and
  the open one has the color and the rule of the open page in the navigation. So do
  Comments and History on an issue, now real tabs, and the columns of a board on a
  phone. Those stay `aria-pressed`, because wide windows show all columns at once.
- Another tab starts at its top. After closing, the dialog starts at the first
  tab again. `v-model:tab` opens it at another one.
- Keys with Alt, Ctrl or Command are left to the browser.

**Errors.** A tab with an error says "Check this tab" beside its name, for
everyone and not by color alone. `focusError` opens the tab of the first field
with an error. Every form already calls it after a refused save. Watching the
errors in the dialog instead could change the tab while someone types, and
would miss a second save with the same error.

**Dialogs in dialogs** use the browser's top layer. It makes the outer dialog
inert, closes only the inner one on Escape and gives the focus back. The outer
one stays open, so its tab, scroll position and entries remain. Keys do bubble
from an inner dialog in the outer one's content, so `AppDialog` ignores Escape
from another dialog, and `cancel` and `close` from anything but itself. The
`cancel` of a file chooser bubbles too, and would have closed the dialog.
The inner dialog stands after the outer one's form, not inside it: HTML has no
nested forms, and a `submit` would reach both.

**A click outside** never closes a dialog. The X and Escape ask first when
`dirty` is set. It covers the whole dialog, so changes in an inactive tab count.

## What changes

- `web/src/ui`: `AppDialog`, and new `TabList`, `TabPanel` and `tabs.ts`.
- `web/src/issues/ScreenTabs.vue` uses them. The note about an error wraps after a
  long name instead of squeezing it.
- `AppButton` has a `tab` look, for `TabList` and `BoardCards`.
- `web/src/app/focus.ts`: `focusError` opens tabs.
- `/components` shows a large dialog with three tabs and a dialog inside it.

## Tests

Component tests cover keys, errors, reopening, and events from an inner dialog.
`web/e2e/large-dialog.spec.ts` covers sizes, scrolling, two dialogs with Escape
twice, a click outside, a failed save, and 320 pixels in English, German and
Hebrew.

## Left for later

Moving pages into dialogs, and addresses for them, is U4.
