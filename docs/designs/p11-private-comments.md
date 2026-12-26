# P11: Comments for a role or group only

Follows [security levels for issues](p7-issue-security.md). The steps are in the
[plan](../superpowers/plans/2026-12-26-private-comments.md).

## Why

A team wants to note something on an issue that not everyone who follows it
should read. Today the only way is to hide the whole issue. A limited comment is
useful only if nothing else gives it away, so hiding is most of the work.

**Done means:** a comment can be for one role in the project or one group. For
everyone else it doesn't exist: not in lists, totals, messages or errors.

## Decision 1: who can read a limited comment

- people who can see the issue and have the role in its project, or are in the
  group
- its author, always, also after leaving the role or group
- server administrators, who see everything, as with security levels

Project administrators get no exception. They can read it if they have the role.
The alternative, letting them read everything, would tell every lead what a
smaller circle keeps to itself.

People can choose only roles they have in the project and groups they are in.
That includes administrators. Choosing any role would let someone write to people
without being able to follow the conversation. It would also need a list of
groups, which only server administrators may read.

## Decision 2: the request

The documented `visibility` with `type`, `value` and `identifier`, on `addComment`,
`updateComment` and a comment in `doTransition`.

- The name or the identifier is enough. If both are sent they must agree. Names
  ignore case. A role's identifier is its name, a group's is its ID.
- Anything unknown gets 400 at `visibility`, or at `comment` in a move. Nothing
  is dropped, because the comment would then be open.
- An edit without `visibility` keeps the limit. `null` opens the comment to
  everyone. An older client that only sends a new text must not open it.
- An author who has left the role can still edit, and can send the old limit.

`GET /rest/gidora/1/issue/{issueIdOrKey}/comment-visibility` lists what the person
can choose. The alternative was to work it out in the browser from the project's
members and the person's groups. That would repeat the server's rule there.

## Decision 3: one condition

`access.VisibleComment(comment, issue, viewer)` stands beside `VisibleIssue`. Each
statement that reads comments, or messages about them, uses both. A test reads
the source and fails for a statement without it. Limits are checked while
reading, so leaving a role or group ends access at once.

A comment has a type and the ID of its role or group. The type stays when the ID
goes, see decision 6. Existing comments have neither. The upgrade adds columns
without defaults and took one second with a million comments.

## Decision 4: hidden is the same as missing

Reading, editing and deleting a hidden comment answer 404 with the text for one
that never existed. Totals and pages count only what the person sees.

**The issue's update time** changes only if everyone can see the comment, before
or after the change. Otherwise a new time without a visible reason would give the
comment away. The price: sorting by update and programs that ask for recent
changes don't notice a limited comment.

These traces remain:

- IDs of comments have gaps, as they do after deletions and across projects.
- The author, and mentioned people who can read the comment, start to watch the
  issue. The list of watchers shows them.
- A move changes the update time and is in the history, as always.

## Decision 5: messages

Someone who can't read a comment isn't told about it, and a mention doesn't make
them watch. In a move they hear of the new status instead. The access is checked
when the message is made, when it is shown or counted, and when the email is sent.

When fewer people can read a comment, the others' messages are deleted, along
with emails that wait. When more people can read it, nobody is told of what is
old, only of mentions that the edit adds. If messages were only hidden, opening a
comment again would show old ones as new.

## Decision 6: deleting a role or group

The comment stays closed. Only its author and server administrators can read it,
and the author can choose new readers. The API shows the type with an empty
`value` and no `identifier`.

The documentation lets `swap` and `swapGroup` hand comments to the replacement. We
don't, because people who could never read them would suddenly do so. Refusing
the deletion would tell whoever deletes that there are limited comments, and one
forgotten comment would block it. The dialogs say in general what happens to
limited comments, without saying whether there are any.

## Decision 7: Jira import

A limited comment comes over if Gidora has a role or group of the same type and
name, ignoring case, when the import runs. The report counts these. Others stay
in Jira and are counted as before, and so are internal service desk comments.
Create the roles and groups first and check what they mean here: only the name is
compared. Importing the rest as closed was the alternative. Nobody could tell
why they are there, and mostly nobody could read them.

## Decision 8: locks

Writing locks the groups that are being chosen along with those that give roles,
in the usual order, and then the roles. Someone who is removed at that moment
either still counts or is refused.

## What changes

- **Contract:** `visibility` is accepted, and `getCommentVisibilityChoices` is new.
- **Server:** migration, `internal/access`, comments, moves, watching, messages,
  email and the import. Version 2 takes the same `visibility`.
- **Web:** "Who can read it" below the editor, also in the dialog of a move. It
  starts with everyone each time. A limited comment has a lock and a sentence
  that names its readers.

## Tests

Server: each kind of reader in lists, totals, pages and single requests, equal
answers for hidden and missing, choices and refusals, narrower and wider, moves,
messages and emails, deleted roles and groups, leaving during a write, version 2,
import, upgrade and the source test. Browser: add, edit, move, a second person,
a refusal, and three languages at 320 pixels with axe.

## Left for later

- Internal comments of service desks.
- A default limit for a project.
- Warning in the mention list that someone can't read the comment.
- Files belong to the issue, also if a limited comment refers to them.
