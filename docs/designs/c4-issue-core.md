# C4: Issue create, read and edit

Issue: [#4](https://github.com/occupysaas/gidora/issues/4)

## Decisions

**Types and statuses.** Every project has the types Task, Bug and Story, and the
statuses To Do, In Progress and Done. The maintainer chose these. With the five
priorities they are a list in `internal/metadata`, not database tables, because
nobody can change them in 0.1.0. The IDs match the mock data.

**Rich text.** The web app will show paragraphs, headings, bold, italic,
strikethrough, code, links, lists, quotes and dividers. The server accepts any
well-formed document and stores it unchanged, so a table from an API client
isn't lost. W1 builds the view, with a placeholder for the rest. The view must
not trust addresses in content it doesn't know: the server checks only links in
text.

**Who may do what, until P2.** Members of a project can create, edit and assign
its issues. The project lead and administrators can delete them. An issue in a
project you can't see answers like one that doesn't exist.

**Issue numbers** come from a counter on the project, raised in the same
transaction. A failed attempt leaves no gap, and the key of a deleted issue is
never used again. Keys are found in any case, as documented.

**Edits lock the issue** and change only the fields that were sent, so two
people who edit different fields at once don't undo each other.

What differs from the published API is in
[docs/compat/decisions.md](../compat/decisions.md).

## For later items

- Q2, B1 and B3: list issues with `list` in `internal/issues`. It limits the
  result to projects the viewer can see.
- W3: nothing records an issue's history yet.
- B2: the status can't change yet. The resolution follows from it.
