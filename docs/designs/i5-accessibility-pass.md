# I5: Keyboard and screen-reader pass

Issue: [#27](https://github.com/occupysaas/gidora/issues/27)

## Decisions

**Target:** WCAG 2.2, level AA.

**Supported for 0.1.0:** NVDA with Firefox and Chrome on Windows, VoiceOver with
Safari on macOS and iOS, Orca with Firefox on Linux, TalkBack with Chrome on
Android.

**Nobody has used a screen reader on Gidora yet.** This pass used a keyboard,
the accessibility checker axe and screenshots, in Chromium with the mock
server. It covered every page and most dialogs. What only a person can try is
listed below.

**The focus never gets lost.** When a button goes away with what it did, the
focus moves to the nearest thing that stays. "Show more" goes to the first new
item. "Try again" goes to the heading above it. A refused form goes to its first
field with an error. Buttons aren't disabled while their request runs.

**Escape can't lose text.** Browsers let a page stop only the first Escape in a
dialog. With unsaved changes, Gidora handles the key itself, and the question
gets the focus.

**Empty and failed areas are announced,** except the empty columns of the board.

**In a window lower than 30rem,** such as at 400% zoom, a dialog scrolls as a
whole. Its title and buttons would otherwise leave no room for the form.

**Forced colors** show the current page and pressed buttons in the system's
highlight color.

**The skip link leaves the address alone.** On the password page the address
holds the link's secret.

**A search from the query box keeps the query box,** even if the simple controls
could show it. Otherwise the box would go away while someone is in it.

**Tests** run axe in light English and dark Hebrew. The other specs already
cover dark English and light German and Hebrew.

## To try with a screen reader

With each supported pair:

- Sign in with a wrong password, then with an empty field.
- Move between pages. Is the new heading read once?
- Create an issue with mistakes. Are the errors read, and not twice?
- Write a comment with bold text, a list and a link. Are the tools and their
  state clear?
- Move an issue on the board and in the backlog with the Move dialog.
- Search, sort and show more. Is the number of results read?
- Close a changed form. Is the question read before its first button?
- Copy a new API token. Is "Copied" read?
- Use Hebrew, with names and issues in other languages.
- On a phone, open the menu and go through a dialog by swiping.

Also try the date field, lists that are open when Escape is pressed, and Windows
contrast themes.

## Left for later

- On a phone, and on a wide screen at high zoom, Tab goes from an issue's
  description to its comments and then back up to the type and labels. The
  order on screen was chosen in [W1](w1-issue-page.md), and the wide layout
  needs the other one.
- Required fields aren't marked before someone makes a mistake.
- Sorting search results needs a window of at least 80rem, or JQL.
- Errors in JQL come from the server in English.
