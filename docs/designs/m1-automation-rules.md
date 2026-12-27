# M1: Rules in the server

[Issue 204](https://github.com/occupysaas/gidora/issues/204) · [Plan](../superpowers/plans/2026-12-26-automation-rules.md) · [Guide](../automation.md)

## Why

"When someone comments on a closed bug, open it again." "What arrives with the label `urgent` goes
to Mei." Teams do this by hand and forget it. [Actions after a move](s9-actions-after-moves.md) cover
moves only, and only a server administrator can set them up.

**Done means:** a project administrator names an event, a JQL condition and what to do. Gidora does
it soon after the change, once, with no more rights than that person has. The history says that a
rule did it. A rule that no longer works is turned off and says why.

This is the server's part. M2 adds the page, M3 a schedule, M4 messages. The operations
below are what M2 needs.

## Decision 1: in whose name

A rule belongs to one project. People who can administer the project make rules. A rule acts for
the person who last saved it, and with the rights that this person has when it runs. The author of its
changes is this person.

The alternative, an account of its own for rules, would need rights of its own. Then a project
administrator could do through a rule what they can't do themselves.

**Someone else who saves a rule, or turns it on, takes it over.** The answer says so with `person` and
`takenOver`. Nobody can name another person. Only turning a rule off or deleting it takes nothing
over. A save sends the `version` that it was made from. If someone saved in between, it gets 409, so
nobody takes over something that they haven't seen.

**What the person needs:** to administer the project, and the permission for each action in the whole
project. One that they only have as reporter or assignee of an issue doesn't count, or the rule
would work for some issues and fail for others without a visible reason. It is checked when the rule is
saved and before each run.

## Decision 2: events

| Event | When |
|---|---|
| `created` | An issue is new |
| `changed` | Each new entry in the history of an issue, moves too |
| `moved` | The status is another one |
| `commented` | A new comment, also one that comes with a move |

As with webhooks and notifications, one action on many issues (closing a sprint, deleting a
status) and the import from Jira start nothing. A hundred runs that nobody asked for would be
hard to undo.

**An event only counts if the rule's person can see it**, both when it happens and when the rule runs:
the issue with its security level, the comment with its limit, and the entry in the history. What they
can't see leaves no trace, not even in the log. If they can't see the project at all any more, an event
still waits for the rule, so that its run turns the rule off.

## Decision 3: the condition

One JQL query, or none for every issue. It is checked when it is saved and evaluated for the rule's
person when the rule runs. So it is about the issue as it is then, as for webhooks. An order at its end has no effect.
Text conditions of our own would be a second language to learn, and the search can do it already.

**A query can name something that not every administrator of the project can see**, such as another
project. Someone who couldn't run it gets `jqlHidden` instead of the text, like with
[shared filters](a13-shared-filters.md). They can turn the rule off, delete it, or save it with a
condition of their own, but not take over one that they can't read.

## Decision 4: actions

They have the shape of the actions after moves: `ruleKey` and `parameters`, all text. Up to 10,
carried out in their order.

| Rule | Parameters |
|---|---|
| `system:update-field` | `field`, `mode`, `value`, as for moves |
| `system:change-assignee` | `type`: `to-selected-user` with `accountId`, or `to-unassigned` |
| `gidora:move` | `statusId`: the first move to this status that the person may make. Nothing if the issue is there already |
| `gidora:comment` | `text`: plain text, a comment that everyone sees who sees the issue |

`to-current-user` and `to-default-user` are refused: it would be unclear who the first one is, and the
second means nobody.

**Each action is a request of the person**, through the same code: permission, screens, required fields,
conditions of moves, history, notifications, webhooks. This differs from the actions after a move. Those skip
what doesn't fit and ask for no permission, because a server administrator wrote them and whoever moves an issue can't
repair them. A rule has someone who can, so what doesn't fit is a failure. What the two share is the
format, the check when saving and how a text becomes a value.

Setting fields together in one save would make shorter histories, but then an action couldn't
depend on the one before, and a move needs a request of its own anyway.

## Decision 5: the queue, and exactly once

`events.Queue` already runs in the transaction of each change. For the three kinds of events
above it now also adds a row to `automation_events` for each rule that waits for this event. It
runs after the change is committed, so nobody who edits waits for a rule, and a
restart loses nothing.

The table isn't shared with webhooks. A webhook sends to the outside, may do so twice, and holds the
order for each address. A rule changes the database, exactly once, in the order of the project. Only the
place where the events come from is the same.

**One transaction** locks the project, carries out all actions, writes the log and deletes the event. If
an action fails, the actions before it are undone too, and the log says which one it was. If the server dies, nothing
happened and the event is still there.

**One project never holds up others for long.** Four events are worked on at once, in all servers
together at most one for each project. The project's row is the lock that every change of an issue takes. A
worker skips a project that is locked and takes another one, by chance. A run that takes longer than 30 seconds is
stopped. Within a project the events go in their order.

**Errors that aren't the rule's fault**, such as a lost connection, are tried again after 10
seconds, 1, 5 and 15 minutes. The other events of the project wait, to keep the order. After the fifth try
it counts as a failure.

**Lock order:** the project first, then as in `access.RequireOnIssue`, and rules, their events and their log
after that. Whoever changes a rule holds the project too.

## Decision 6: no endless loops

- What a rule does carries the rules that led to it. A rule never starts again in such a chain, so
  neither itself nor two rules that start each other can go on.
- A chain has at most 3 rules.
- Everything that one run does counts as one event for another rule. Without that, 10 actions
  and 20 rules would make hundreds of thousands of runs from one change.

## Decision 7: when a rule is turned off

Before each run and each trial the same checks are made as when saving. `stopped` says why the
server turned a rule off:

| `stopped` | Because | `problem` |
|---|---|---|
| `account` | The person's account isn't active | |
| `access` | The person can't see the project any more | |
| `permission` | A permission is missing | Its key |
| `invalidAction` | A status, field, choice or person that an action names is gone or can't be used here | What is wrong |
| `invalidQuery` | The JQL no longer works | The message of the search, only for those who see the JQL |
| `failing` | 10 runs failed one after the other | |

**Deleting a status, a field or a choice isn't refused** because a rule names it, unlike with moves.
The administrators of fields and workflows don't know the rules of each project, and a list of
names would tell them about projects that they can't see. The rule is turned off at its next event.

Others stay as they are: JQL finds a project by its former key. In the trash a project's
rules wait, and events from before are dropped. Deleting the project, or loading the demo again, deletes them.
Turning a rule off drops what waits. Turning it on starts with what happens from then on.

## Decision 8: history

An entry or comment by a rule has the person as its author. **Everyone who sees it learns that a rule did
it.** Only who can administer the project also gets the ID and the name of the rule. A name such as
"Hide reports about the lawsuit" is written for administrators, and people who see the issue may not know that
there are rules at all.

The history uses `historyMetadata` with the type `gidora:rule`, which is published for what
"caused" an entry. For comments there is nothing published, so they have `automation`
with the same content. If the rule is deleted, the mark stays without a name.

## Decision 9: notifications and watching

The person hears nothing about what a rule does for them, like about their own changes. Others
hear of it as usual. A comment by a rule doesn't make the person watch the issue, or they would
soon watch every issue of the project.

## Decision 10: the log

The last 100 runs of each rule: when, for which issue, and which action went wrong with which message.
An event that the condition leaves out isn't written down. **Readers get only runs for issues that
they can see**, and the total counts only those. So no answer has a count of failures or
of waiting events. That a rule was turned off after 10 failures is shown even if the reader can't see
the issues.

## Decision 11: trying a rule

`POST …/rule/{id}/try` with an issue does what a run would do, as the person who asks, and then undoes it. It
says whether the condition matches, what would change, and what goes wrong. The rule can be off, so
save it turned off, try it, and turn it on. The alternative, working out the result without doing it, would be a
second set of rules that is wrong sooner or later. Nothing is sent, because notifications and webhooks
are undone too.

## Decision 12: operations and limits

Below `/rest/gidora/1/project/{projectIdOrKey}/rule`, only for people who administer the project. Others who see
the project get 403, everyone else 404. Jira's published descriptions have no operations for rules.

A project can have 20 rules, a rule 10 actions, a name 100 characters and a text 10,000.

## What changes

- **Database:** `automation_rules`, `automation_events`, `automation_runs`, and `rule_id` for entries
  in the history and comments.
- **Server:** `internal/automation`. `internal/events` queues for rules and carries the chain in
  the context. Saving an issue and adding a comment can run in a transaction that is already open.
  `search.Match` works for people who aren't server administrators.
- **Web:** the history and the comments say "by a rule". The mock server has the operations.

## Tests

Server: privacy and permissions of every operation, bad input, limits, taking over, hidden JQL. Each event
and each action. The person loses their account, access or a permission. Limited comments and security levels.
Rollback of a failed run, two workers at once, trying again, chains, 10 failures. Deleted statuses, fields
and issues, the trash. History and comments for administrators and others. Trying leaves nothing behind.
In the browser: the mark, in three languages with axe.

No test measures time. They run what is due by calling `RunDue`.

## Left for later

- The page (M2), schedules (M3), messages (M4).
- Telling the person when their rule is turned off. It needs a new kind of notification.
- The mark in the changelog of webhooks.
- Conditions about the change itself, such as "from To do to Done".
