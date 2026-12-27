# A4: Links between issues

Follows [history](w3-comments-activity.md), [security levels](p7-issue-security.md),
[issue types](a5-issue-types.md) and [webhooks](h1-webhooks.md). The steps are in the
[plan](../superpowers/plans/2026-12-26-issue-links.md).

## Why

Work depends on other work. Today people write "waits for DEMO-7" in a description, where
nobody finds it from the other side, and nothing shows when the wait is over.

**Done means:** two issues can be linked on the issue page and with the documented
operations, both show it, JQL finds linked issues, administrators manage the kinds, and
someone who can't see one of the two issues finds no sign of the link.

**Not here:** parents and sub-tasks (A6), links to pages outside Gidora, links in the import.

## Decision 1: tables

`issue_link_types` has a name, an outward and an inward description. Four kinds of our own
have the IDs 1 to 4: Blocks, Duplicate, Relates and Causes. The app translates them while they
are unchanged. New ones start at 10000.

`issue_links` has a kind, a source and a destination. "A blocks B" has the source A. There
is one row for a link, not one for each end, so the two sides can't disagree. Both ends and
the kind are foreign keys that delete the link with them.

In requests `inwardIssue` is the source and `outwardIssue` the destination. This is the
direction in which answers use the names: on A, the entry has `outwardIssue: B` and is read
with the outward description. The published text describes these two names in ways that can be
read both ways, so this is in the list of decisions.

## Decision 2: a link shows only to people who see both issues

| Place | How |
|---|---|
| `fields.issuelinks`, `GET issueLink/{id}` | The other issue is read with the same filter as any issue. Without it the link is left out, or 404. |
| History, and changelogs of webhooks | See decision 3. |
| `updated`, and sorting by it | See decision 4. |
| JQL | The key must be an issue that the person sees, or the error is the one for an unknown key. The result only has issues that they see. |
| Duplicates and the limit | Someone who links sees both ends, so "exists already" says nothing new. The limit counts only links that they see. |
| Number of links of a kind | Only for server administrators, as one number for the whole server. |
| Notifications | None are sent. |

Security levels, projects in the trash and lost access count when something is read, because
nothing about visibility is stored with a link. Restoring a project brings its links back.

## Decision 3: history stores which issue an entry is about

Both issues get an entry with the field `Link`, such as "blocks DEMO-2". The stored item
also has the ID of the other issue. `shownChanges`, the one piece of SQL through which the
page, the API and webhooks read history, leaves out items whose other issue the reader can't
see. An entry with nothing left disappears, also from the count. The ID itself isn't sent.

If the other issue is deleted for good, nobody sees the entry any more: there is nothing
left to check it against. The alternative, to keep the text for everyone, would name an
issue to people who never could see it. Deleting an issue or a kind writes no
entries, because one click could write thousands.

## Decision 4: `updated` changes only when everyone can see why

The brief asked for a new `updated` on both issues. The code proved that wrong for some links:
a new time without an entry tells people that something hidden happened, and moves the issue in
lists. Limited comments already follow this rule. So `updated` changes if both issues are in the
same project and neither has a security level. Then the same people see both. For
other links the history entry is the only trace, and `updated` stays. An edit
with `update.issuelinks` changes the time of the edited issue, as every edit does.

## Decision 5: permission

`LINK_ISSUES`, "Link issues". The upgrade gives it to everyone who holds `EDIT_ISSUES`,
in every scheme, so nobody loses or gains more than linking.

To add or remove a link a person must see both issues and have the permission on one of them.
A request doesn't say on which page the person was, and the published description of deleting
says the same. Requiring it on both would stop a team from noting that it waits for
another one. Without the permission the answer is 404, as published. With a comment, the
permissions to link and to comment are needed on the issue that gets the comment, `inwardIssue`.
In `update.issuelinks` it is the permission on the issue that is created or edited.

## Decision 6: rules for links

- No link from an issue to itself: 400.
- The same kind and direction exist once. As published, sending it again answers 201 and only
  adds the comment. If both descriptions of a kind are equal, the reverse is the same link.
- An issue can have 200 links that the person sees. More is 413, as published.
- `update.issuelinks` takes `add`, when creating and editing. It isn't in the forms' metadata,
  because the web app has its own dialog. Moves refuse it.

## Decision 7: kinds

Only server administrators change them. Names and descriptions have 1 to 60 characters on one
line. Names are unique ignoring case. Statuses follow the published operations: 404 for people who
aren't administrators and for a name in use, with the reason in `errors.name`.

Everyone who sees a project can read the kinds. Others get an empty list.

Deleting a kind deletes its links at once, as published. The page first says how many. This
number comes from our own operation `GET /rest/gidora/1/issue-link-types`.

## Decision 8: locks

People who link lock both projects first, in the order of their IDs and in one statement, then
everything that `RequireOnIssue` locks for one of the issues, then the other issue. Whoever
locks an issue holds its project, so two people who link in opposite directions wait for
each other instead of failing. Which issue the permission is read from is decided
before the locks and checked again under them.

Deleting a kind locks the table of links against writers and nothing else after it. Adding a
link with a kind that is deleted meanwhile fails on the foreign key and answers 404.

## Decision 9: search

`issue in linkedIssues(DEMO-1)` and `not in`, optionally with a description:
`linkedIssues(DEMO-1, "is blocked by")` finds what stands under this heading on the page of
DEMO-1. It takes the place of the list, like `membersOf()`. The search builder doesn't offer it
and keeps such a query as text. `issueLinkType` is left out: it has to hide links
that exist, in both directions of every comparison, and that isn't small.

## Decision 10: the issue page

A section lists the links by description, with type, key, title and status. A dialog picks the
description and finds the issue by key or title. Removing asks first, as for files.

A notice at the top says which open issues block this one: links of the kind with ID 1,
whatever its name is, whose issue has a status in a category other than done. A name
wouldn't work, because administrators can change it. If they delete the kind, there is no notice.

A move doesn't check links. A later rule could: conditions of moves are read in one place,
`moves` in `internal/issues/transitions.go`. A condition "no open issue blocks this one" would
have to count hidden issues too, and then tell people that something they can't see is in the way.
That needs its own decision.

## Decision 11: what hears about a link

Nobody is notified, as for other small edits. Webhooks for `jira:issue_updated` get
both history entries as far as their owner sees them. `issuelink_created` and
`issuelink_deleted` are left out: events are kept for each issue and read again when they are
sent, which a deleted link with two issues doesn't fit.

## What changes

- Migration, `internal/issues/links.go` (links), `internal/linktypes` (kinds).
- `internal/issues`: history filter, `issuelinks` in answers, create and edit.
- `internal/access`, `internal/jql`, `internal/search`, `internal/demo`, version 2 of the operation.
- Web: section and dialog on the issue page, notice, page for kinds, history, permission, mock server.

## Tests

Against the real database: privacy in every place of the table above, permissions, bad input, both
directions, equal descriptions, comment with visibility, the limit, create and edit, concurrent
links in opposite directions, kinds, JQL, webhooks, trash and restore, the upgrade. In the
browser: add, remove, blocked notice, kinds, three languages at 320 pixels with axe.

## Left for later

Links in the Jira import, events for links, a condition for moves, `issueLinkType` in JQL,
linking while creating an issue in the web app.
