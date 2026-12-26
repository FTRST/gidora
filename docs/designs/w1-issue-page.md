# W1: Issue page

Issue: [#6](https://github.com/occupysaas/gidora/issues/6)

## Decisions

**Address:** `/browse/DEMO-12`.

**Order on a phone,** chosen by the maintainer: key and summary; status,
assignee and priority; description; then type, labels, due date, reporter,
project and dates. On a wide window the details are a column beside the
description.

**Editing in place.** Clicking a value opens its editor with Save and Cancel.
Each field is saved on its own, so changes by others to other fields survive.
The status is read-only until B2.

**Descriptions are edited as text with simple marks,** such as `**bold**`, until
there is a full editor. Before offering to edit, the page turns the document
into text and back. If the result isn't the same document, the description is
read-only, so a table or anything else unknown can't get lost. The conversion is
in `web/src/richtext/text.ts` and W3 can use it for comments. W2 has since
replaced this with [an editor](w2-issue-forms.md).

**Built-in names are translated** in the browser. The server always sends the
English ones, as clients expect.

## Left for later

- A way to get to an issue: the board (B1), the backlog (B3) and search (Q3).
- A full editor with a toolbar.
- Asking before leaving the page with an open editor.
