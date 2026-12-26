# N1: Watching issues

Issue [#84](https://github.com/occupysaas/gidora/issues/84)

## Why

People need to find issues they follow and see who else follows them.
Watching must leave the issue's dates and history alone.

## Decisions

- Everyone with access can see the list and change their own choice, including
  Viewers. Project administrators can change another person's choice. Require
  an active account with access. Filter at read time so restoring access also
  restores the watch. Deleting rows on removal would lose that choice.
- Store one yes or no per issue and account. No row means automatic watching
  can start. Insert without replacing a choice when someone becomes reporter
  or assignee or adds a comment. A separate account switch affects future
  events only. Changing it must not discard existing watches.
- Use account IDs. Repeating a change succeeds. List people by name then ID.
  Return the count and personal flag with issues and fetch names on demand.
  This keeps names out of board and search results.
- Use the same people lookup as assignee and the same set comparisons as
  labels. Negative comparisons skip empty lists. Sort by ordered account IDs
  for stable pages.
- Use immediate buttons for both settings. There is no draft to lose. Managing
  other people's watches is available through the API.

## What changes

A migration seeds reporters and assignees. One SQL function supplies visible
watchers for reads and search. Issue and comment transactions insert new
watches. The issue page shows a count and a list. The account page explains
which actions start watching. The mock follows these rules too.

## Tests

Check role changes, hidden projects, repeated requests, account preferences,
automatic watches, field selection, history, JQL and the translated pages.

## Left for later

Sending notifications belongs to N2. A search for `watcher` checks each issue that
is left after the other conditions. It may need its own index when projects get large.
