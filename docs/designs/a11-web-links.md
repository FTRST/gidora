# A11: Links from issues to other pages

[Issue 220](https://github.com/occupysaas/gidora/issues/220) · [Plan](../superpowers/plans/2026-12-27-web-links.md)

## Why

People need to find a design or support request from an issue and see where
a link goes before opening it.

## Decisions

- A web link belongs to one issue. A4 needs two visible issues. Here the
  issue alone governs reads and its Link issues permission governs writes,
  including deletion. A hidden issue or a link on another issue gives 404.
- Store the request as JSON with a unique index on the issue and global ID.
  Separate columns for icons and application details would duplicate the
  contract. A repeated global ID replaces the data and keeps the numeric ID.
  Without one, each POST adds a row. PUT replaces by numeric ID.
- Use RequireOnIssue in the usual order from project through schemes,
  groups and roles to one issue. Under that lock check duplicates and the
  limit of 200, so concurrent requests cannot both take the last place.
- Require a one-line title of up to 255 characters, a global ID of up to
  255 characters if supplied, addresses of up to 2048 characters and a
  request of up to 16 KiB after encoding. Bound the whole list since
  there is no paging.
- Accept HTTP and HTTPS with a host and no credentials, including for
  optional icon addresses. Never fetch a page or icon. Show the browser's
  host separately from the title. A preview could contact a private site.
- Record old and new titles and addresses in history. The usual issue
  update event carries that change. Skip identical replacements.

## What changes

Six remote link operations, one table, mock support and a list under
Linked issues. The dialog keeps details supplied by API clients.

## Tests

Cover issue visibility, permissions, replacement, limits, unsafe addresses,
history, keyboard use and narrow screens in both directions.

## Left for later

Page previews and importing links.
