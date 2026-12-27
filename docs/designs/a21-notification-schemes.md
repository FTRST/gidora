# A21 Notification schemes

[Issue 230](https://github.com/occupysaas/gidora/issues/230)

## Why

Until now everyone hears of the same things: a new assignee of the assignment, watchers of a
changed status and of a new comment. Some projects want the lead to hear of new issues, or a
group to hear when something is finished. And someone who wants a colleague to look at an
issue needs a comment that stays there for everyone.

## Decisions

### Schemes

- **A scheme lists who hears of which event, and each project uses one.** One table holds the
  schemes and one the lines (event and recipient), like permission schemes. Settings in each
  project would need no scheme, but then fifty projects need fifty edits, and the published API
  has schemes.
- **The default scheme does exactly what happened before.** Every project has it after the
  update, and new projects start with it. Administrators can edit it, like the default permission
  scheme, but not delete it. Choosing another default can come later.
- **A scheme only adds candidates.** People's own settings still decide, nobody hears of
  something they can't see, the person who made the change isn't told, and one change gives each
  person one notification. Access is checked when it is written, listed, mailed and sent to a
  device. Mentions don't depend on the scheme, because the writer chose whom to tell.
- **Events** have the published IDs: created (1), edited (2), assignee changed (3), finished (4),
  comment added (6), reopened (7), work logged (10), any other change of status (13) and comment
  edited (14). Finished means that the status moves into a done category, reopened that it leaves
  one. The others are refused: Gidora has no such event, or the notification would be deleted
  with its issue.
- **Edited** is about the issue's own fields. A link or parent is left out, since not everyone
  told can see its other end. Attachments, boards and sprints stay quiet, as before.
- **Recipients** are the assignee, the reporter, the watchers, the project lead, a role, a group, a
  person and a people field. A line for the person who made the change is refused, as it would never
  tell anyone. An email address is refused because it has no account whose access could be checked.
  Component leads and group fields are left for later.
- **Two new kinds in people's settings.** `update` holds everything that isn't an assignment, a
  mention, a status or a comment, and stores what happened. `message` is for messages from people,
  so that turning off rules doesn't silence colleagues. One kind for each event would make the
  settings long, and nobody would hear more precisely.
- **Roles and groups together reach at most 100 people for a change.** Only people who can see the
  issue count. If there are more, these lines tell nobody, as with mentions of large groups. Telling
  the first 100 would look right and be wrong. The other lines still work. The database works all
  this out in the one statement that inserts the rows.
- **Only server administrators edit schemes and choose one for a project.** People who manage a
  project see its scheme. The published update of a project chooses the scheme. Every change
  raises the version, and a change based on an old version gets 409. A scheme in use, also by a
  project in the trash, can't be deleted.
- **Locks**: a change takes groups, roles, fields and then the scheme. A project that chooses a scheme
  takes the scheme after everything that `access.Require` locks. So both have the same order.
  Sending reads the scheme without a lock: a change saved at that moment may count or not.
- **Bulk changes** collect recipients by scheme and still send one summary. **Rules** act as their owner,
  so their changes follow the scheme and the owner isn't told. The recipients of a rule's own
  message are chosen in the rule, so the scheme doesn't matter there.
- **Private comments and work.** An edited comment, and a work entry limited to a role or group, tell only
  those who can read them. If they become private later or are deleted, what others heard goes away.

### Messages from people

- **Tell people** sends plain text to the inbox and, by each person's settings, to email and devices.
  It needs the permission to add comments: whoever may write to all readers may also write to some.
  Seeing an issue alone would let anyone with read access send messages.
- **The answer is the same whoever got it.** Whoever can't see the issue gets nothing, and the sender
  isn't told. People must be in the sender's directory, and groups must be ones that the project
  can mention.
- **Limits**: 100 people and 1,000 characters a message, 30 messages and 1,000 recipients a person in a
  rolling hour. Named people count whether or not they can see the issue, so the limits don't tell. Of a group,
  only members who can see the issue count, as for mentions. An advisory lock for the sender
  (712410), taken last, keeps two messages from passing the limit together.
- It changes nothing in the issue, and starts no rules or webhooks. HTML is refused, not converted.

## What changes

A migration adds the schemes, the scheme of each project, the new kinds and the hourly limits.
`internal/schemes` has the ten operations for schemes and `internal/issues` the one for messages. `Send` in
`internal/notifications` joins the scheme. The web app has pages for administrators, a section in the
project, and a button on the issue. Counts of schemes on the pages of groups, roles and fields include these.

## Tests

The default scheme behaves as before. Each event and recipient, the choices, the order of kinds, the limit for
roles and groups, private issues, comments and work, bulk changes and rules. Rights, versions, deletion and
bad input for schemes and messages. In the browser: administration, the project, a message, width and accessibility.

## Left for later

Another default scheme, component leads, group fields, voters in the dialog (the API has them), attachments
and links as events, HTML in messages, and limiting a message further by group or permission.
