# F9 Choose the columns of search results

[Issue 148](https://github.com/occupysaas/gidora/issues/148) · [Plan](../superpowers/plans/2026-12-26-search-columns.md)

## Why

A team that plans by due date and one that reviews files need different
tables. So far everyone gets the same seven columns, plus custom fields only
when the query uses them.

## Decisions

**The address keeps the columns** as `columns=issuekey,summary,duedate`, like
the query, so a link and Back show the same table. It holds field IDs only,
because names repeat and change. Unknown and repeated IDs are ignored. An old
link must still open after a field is gone.

**Four sources, in this order:** the address, the saved filter, the person's
last choice in this browser, the default. The browser already keeps the last
project, language and theme. A choice on the server would need another
operation. The default stays as it was, including up to five custom fields
from the query. Choosing exactly the default forgets the last choice, so the
query's fields appear by themselves again.

**Use the published operations for a filter's columns.** The API description
has `getColumns`, `setColumns` and `resetColumns`, so nothing of our own is
needed. They follow the documented errors: 400 for a filter that is missing
or that belongs to someone else, with the same text for both, and 404 when no
columns were set. The documented 403 for a reader who isn't the owner can't
occur, because filters are private (Q4). An empty list is a saved choice and
differs from none.

**Ten columns besides the key and the summary.** That is as many as the
default could already show. The
server and the page have the same limit. The key and summary always appear.
If a link or an API client leaves them out, they come first.

**Fields that went away are left out when reading**, not removed from the
filter. A field restored from the trash gets its column back. All fields that
the field list calls navigable can be saved, and `issuekey`.

**Save changed columns with the filter's existing buttons.** Update filter
appears when the query or the columns differ from what is saved. A new filter
takes the columns that were chosen, and none if the page shows the default. The
published API saves the query and the columns in two requests. If the second
one fails, the page says so and keeps Update filter.

**A dialog with a checkbox and Move up and Move down buttons for each field**,
like screens and choices. Dragging would need a second way for keyboards.
Chosen fields come first, in order.

**A table on wide screens and cards below that.** With more than eight columns
even a wide screen shows cards, because a table that never scrolls sideways
would break words. Cards have no headings to sort by. A card lists the chosen
fields with their names, because a bare date or person is unclear once the
fields vary. The security level stays beside the summary, whichever columns
are chosen, since it says who may see the issue. So the page always asks for it.

## What changes

- A nullable list of field IDs on each filter.
- Three operations in `internal/filters`, and the same in the mock.
- `web/src/search`: a column chooser, one component for a value, and results
  that request only the fields they show.

## Tests

Check the owner, someone else, invalid, repeated and too many columns, and
trashed, restored and deleted fields on the server. In the browser choose,
reorder by keyboard, reload, use a link with unknown fields and save in a
filter. Check three languages at 320 pixels and a wide screen with 12 fields.

## Left for later

- Sorting by the headings of the new built-in columns.
- Column widths, and exporting results.
- A button that removes the columns from a saved filter. The API can.
