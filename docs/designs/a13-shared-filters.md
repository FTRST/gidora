# A13 Share saved filters

[Issue 200](https://github.com/occupysaas/gidora/issues/200) · [Plan](../superpowers/plans/2026-12-26-shared-filters.md)

## Why

A team that agrees on "bugs to look at today" has to send the query around, and everyone
keeps a copy that gets old. A shared filter stays one filter.

## Decisions

### Who sees a filter

**Private until its owner shares it** with a project, a role in a project, a group, or everyone
who is signed in. A role counts only for people who can see the project. The API's `global` would
include people who aren't signed in, so it is refused. As the *default* for new filters
the published description says that `GLOBAL` means everyone signed in, so there it is accepted and
comes back as `AUTHENTICATED`.

**One SQL function, `visible_filters(viewer)`, answers who sees what,** at each request. It reads
`visible_projects`, `project_roles` and `group_people`. So leaving a group, losing a role,
a project in the trash and a deactivated account end access at once, and nothing is copied.

**The filters of a deactivated owner are shared with nobody** until the account is active again or
an administrator gives the filter to someone. Nobody else could change or withdraw them.
The alternative, to leave them shared, would be more convenient, but nobody would answer for them.

**Everyone may share, also with everyone signed in and with any group.** Sharing gives no rights to
issues, and everyone signed in already sees the names of all groups ([P5](p5-groups.md)). A separate
permission would need a page and a migration for little. A project must be one that the owner sees.
Losing it later doesn't end the sharing. The owner then finds an entry without a name, the
published `project-unknown`, and can only remove it. Sharing with one person isn't offered.

### What a reader gets

**The query runs with the reader's rights,** as before: the page sends its text to the search.

**A reader gets the text only if they could run it.** The server looks up every project, issue, person,
sprint, choice and so on that the query names, with the rights of the reader. If one is missing, `jql`
is left out, and the page shows one message for all cases, which doesn't say what or where. That
costs the reader nothing, because the query would fail for them anyway. The alternatives: to show
the text to everyone would tell names that Gidora hides everywhere else. To refuse sharing isn't
possible, because the members of a group change and may be secret from the owner.

**What the server can't look up is seen by everyone the filter is shared with:** the name of the
filter and of its owner, the description, words to search for, and labels. So the dialog says before sharing that all of
this will be seen.

**Entries for projects that the reader can't see are left out** of what they get about the sharing.

**`favouritedCount` counts only the reader's own star.** A real number would tell the owner that a group
has members, and by sharing with one group after another, how many. Deleting a shared filter warns
that others lose it, without a number.

### Who changes it

**Only the owner** changes, shares and deletes a filter, not administrators, whom the published
description allows to delete. Someone who sees it but doesn't own it gets 403, others 404. The
operations for sharing and columns keep their published codes.

**The owner and server administrators can give it to someone else.** Administrators need this when someone left.
They can list all *shared* filters with `overrideSharePermissions=true`, with name, owner and whom it is
shared with, but without description and query unless it is shared with them. Private filters stay hidden from them,
also those of deactivated people: nobody depends on those. The new owner must be active and visible
to the giver. They get 400 if they have a filter with this name, as published, or 500 filters.
This does tell the giver that such a name exists. A silent other name would confuse more, and each
successful try leaves a filter with that person.
An administrator can't give away someone else's filter if the new owner couldn't run its query: that would
tell the new owner what it names, and only the old owner may decide that. The answer is 400 on `accountId`.
Stars and sharing stay as they are. The old owner keeps access only through the sharing.

**Favourites belong to a person,** in a table of their own. Without access the star has no
effect and the filter is in no list. It is back if access is.

### Contract

**`updateFilter` and `createFilter` take `sharePermissions`** and replace the whole list. A project that comes
with a role means the role, whatever `type` says: Jira answers with `project` for both, and a client
that sends back what it got must not widen the sharing. Everyone signed in replaces all other
entries, and must be removed before others are added. At most 50 entries.

**`createBoard` takes a shared filter** if the caller can read its text, and still copies it.

**Default columns:** only server administrators can change them. Everyone signed in can read them, because
the web app needs them, though the description asks for an administrator. They replace the usual
seven columns. The custom fields that a query names still follow. The order of choices is the address,
the filter, the last choice in the browser, the default. Saving an empty list goes back to
Gidora's own columns: a table without columns helps nobody.

### Web app

A page `/filters` lists the filters that someone can see, with a search, a star, the owner and whom it is
shared with. Administrators can also list all shared filters there, to give them to
someone. The search page gets "Share" beside the present buttons, for the owner. The dialog for sharing saves each
entry at once, like the groups of a project, so there is nothing to discard. A new filter
from the web app is always private at first, whatever the default for the API.

### Locks

The filter, then what it is shared with: projects, groups and roles by ID, `FOR KEY SHARE`. Then the
person who gets a new filter, and its entries last. Deleting a project, group or role takes entries away
after locking its own row, so neither waits for the other in a circle.

## What changes

- A migration: `filter_shares`, `filter_favourites` with the present stars, `search_columns`,
  `users.share_filters`, and `visible_filters`.
- `internal/filters`: `shares.go`, `owner.go`, and reading through `visible_filters`.
- `search.Readable` says which queries someone could run.
- Web: `FiltersPage.vue`, `ShareDialog.vue`, `GiveDialog.vue`, `share.ts`, and small changes to the search page.

## Tests

- Server: every kind of sharing and how it ends, names of each kind that the reader can't see,
  lists, search, stars, bad input, echoes, giving, administrators, boards, columns, migration.
- Browser: share, find, star, copy, a filter whose query is hidden, give, default columns, the usual checks.

## Left for later

- Letting others change a filter (`editPermissions`), and subscriptions.
- `sharedUsers`, which would list people who are hidden elsewhere.
- Filters inside JQL.
- The dialogs to delete a group or role don't say that filters are shared with it.
