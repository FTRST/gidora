# H1: Webhooks in the server

[Issue 207](https://github.com/occupysaas/gidora/issues/207) · [Plan](../superpowers/plans/2026-12-26-webhooks.md) · [Guide](../webhooks.md)

## Why

A chat, a build server or a reporting tool wants to know when an issue changes. Until now
it had to ask again and again.

**Done means:** a server administrator names an address and the kinds of events. Gidora sends
each event there after the change, signed, and again if it fails. Nobody who edits an issue
waits for it, and nobody can use it to look into the server's own network.

This is the server's part. H2 adds a page and the list of past deliveries, H4 the webhooks
that programs register. The tables leave room for both.

## Decision 1: whose view is sent

A webhook belongs to the administrator who made it. Each event is written just before it is
sent, with what that person can see at that moment. If they can't see the issue, the comment
or the project, nothing is sent, and the receiver isn't told that something is missing.

**What this means today:** an active server administrator sees every project, every security
level and every limited comment, except what is in the trash. So a webhook sends those too,
and a limited comment has its `visibility` in the body. The [guide](../webhooks.md) says so
where someone sets one up. JQL can leave out issues with a level, but nothing leaves out
limited comments. The rule matters when the owner loses their rights, and if administrators
ever see less.

If the owner is deactivated or no longer an administrator, the webhook stops. Its state says
`ownerLost` until another administrator takes it over. The alternative was a webhook that belongs to the server
and sees everything. Then nobody would have decided that someone else's system gets private
content, and it would go on after that person left.

**Email addresses and time zones aren't sent**, though the owner could see them. A receiver has
account IDs and names. It can ask for more with a token of its own.

## Decision 2: when the text is written

The queue has only references: which event, which issue, which history entry. The text is
written at each try, by the same code as `GET /rest/api/3/issue/{id}`. So lost access counts at
once, and nothing private waits in the queue. The price: `issue` is how it is now, not how it was
right after the change. `changelog` says what the event changed, and `timestamp` when.

If the issue or the comment was deleted before its turn, there is nothing to write. The event is
dropped, and the one about the deletion follows.

**Deletions** are the exception. What they say is written in the transaction, before the thing
is gone, for each webhook with the view of its owner. JQL is checked there too for a deleted issue. This text waits in
the queue until it is sent.

- An issue takes its comments and files with it. Only `jira:issue_deleted` is sent.
- A project that goes to the trash is `project_soft_deleted`, one that comes back is
  `project_restored_deleted`, one that is deleted for good is `project_deleted`. There are no
  events for its issues. Those still waiting when it goes to the trash are dropped.
- An issue that moves to a level that the owner can't see is no longer mentioned.

## Decision 3: events and their shape

Names and outer shape follow the public documentation.

| Events | Body besides `timestamp`, `webhookEvent` and `user` |
|---|---|
| `jira:issue_created`, `jira:issue_deleted` | `issue` |
| `jira:issue_updated` | `issue`, `changelog` with `id` and `items` |
| `comment_created`, `comment_updated`, `comment_deleted` | `comment`, `issue` |
| `attachment_created`, `attachment_deleted` | `attachment`, `issue` |
| `sprint_created`, `sprint_updated`, `sprint_started`, `sprint_closed`, `sprint_deleted` | `sprint` |
| `project_created`, `project_updated`, `project_soft_deleted`, `project_restored_deleted`, `project_deleted` | `project` |

`issue`, `comment`, `attachment` and `sprint` look as in the API. Descriptions and comments are
documents as in version 3. Everyone who reads the API already understands them. A move is
`jira:issue_updated` with the status in the changelog.

**Which changes send `jira:issue_updated`:** each new entry in an issue's history, except those
that one action writes for many issues. That is one place in the code, so no way to edit an issue
can be forgotten: the form, a move, the board, an estimate, a sprint, a file. A comment is an
event of its own, also when it comes with a move.

**Bulk changes send nothing for each issue**, as with notifications: closing or deleting a
sprint, deleting a status, resolution or security level, publishing or changing a workflow,
restoring a project, and the import from Jira, which sends nothing at all. Ordering or moving up to 50
issues that someone named sends an event for each that changed place. Notifications are silent
there because people would be bothered. A program that follows sprints needs it.

Missing: issue links, worklogs, properties, users, versions, components, boards, votes and
options, and also `issue_event_type_name`, `oldValue` of sprints, and changing the
address with variables. Gidora has nothing for most of them. Watching, the order of sprints and issues, and
settings of a project or board don't send anything.

## Decision 4: JQL

It is checked when it is saved, and evaluated for the owner just before sending. So an issue
that no longer matches after the change isn't sent: with `status = "To Do"` nobody hears that
an issue left To Do. The guide says to name the project or type instead and to look at the
changelog. Remembering whether it matched before would need a search in each edit.

It limits events about issues, comments and files. Those about sprints and projects have no
issue and always arrive. An order at the end is ignored.

If the query no longer works, because a field, sprint or person that it names is gone, the
webhook stops with the state `invalidQuery` and the message of the search. Sending everything would
be too much and sending nothing would go unnoticed.

## Decision 5: the queue

`events.Queue` runs in the transaction of the change: one statement that adds a row for each
active webhook with this kind of event. Without webhooks it finds none. The alternative, one
row for each event and a second step that spreads them, saves little with at most 50 webhooks
and needs another worker.

Nothing waits for a receiver, nothing is sent for what was rolled back, and a crash loses
nothing.

## Decision 6: order, and one sender for each webhook

A sender takes a webhook, not an event. It sends the oldest event that is due and gives the
webhook back. So:

- two processes never send for the same webhook at the same time
- a slow receiver holds up one of eight senders, and the others take turns with the rest
- events of one webhook go out one after the other. At 100 ms for each answer that is ten a
  second.

**Later events of the same issue wait** while an earlier one is tried again. Sending them out of
order would be faster, but a receiver that sees "Done" and then "In progress" ends up wrong. Events
of other issues, sprints and projects go on.

A claim lasts two minutes, longer than a try can take. If a process dies in between, another
one sends the same event again. Each event has an ID that stays the same in every try, in
`X-Atlassian-Webhook-Identifier` as documented, so receivers can drop the second.

## Decision 7: tries

2xx is success. Redirects aren't followed.

- **Again:** no connection, 408, 409, 425, 429 and 5xx. The pauses are 1, 5 and 15 minutes, then 1,
  3, 6 and 12 hours: eight tries in about 22 hours. `Retry-After` can make a pause longer, up to 6
  hours.
- **Not again:** other answers, and an address that isn't allowed. The event is lost.
- **The whole webhook pauses too** after a failure that is tried again: 10 seconds, then twice as
  long each time, up to 15 minutes. A server that is down gets a hundred requests a day
  and not one for each event.
- **Lost:** events wait at most two days, and at most 10,000 for each webhook. Older ones are
  dropped. `lost` counts everything that was given up since the webhook was last turned on.
- **Off:** after three days and at least eight tries without a success, the webhook is turned off
  with the state `unreachable`. What waits is lost. Turning it on starts afresh.

## Decision 8: signature and secrets

With a secret, `X-Hub-Signature` is `sha256=` and the HMAC-SHA256 of the exact body in hex. The
secret has 16 to 255 characters. It is stored readable, because signing needs it. No answer and no
log contains it. The API says only whether there is one.

An address can contain a secret too. Administrators see it, the log doesn't. It can't have a
user name or a password in it.

## Decision 9: which addresses

The check is on the address that is really being connected to, as for
[alerts](n9-live-notifications.md). It moves from `internal/push` to `internal/outbound`, and push
allows exactly what it did.

- Public addresses, on any port, only with `https`.
- Networks in `GIDORA_WEBHOOK_NETWORKS`, such as `10.0.0.0/8,fd00:1::/64`, with `http` too. Only
  whoever runs the machine can set this. A server administrator in the app may be someone else.
- Metadata services of cloud providers and all link-local addresses only if a listed network lies
  within those. `0.0.0.0/0` doesn't open them.
- Certificates are always checked. A proxy in the environment is ignored, because it
  would connect for us and nothing could be checked.

## Decision 10: the test

`POST /rest/gidora/1/webhook/{id}/test` sends a made-up event `gidora:test` at once, within five
seconds, also while the webhook is off. The answer is the status or one of four reasons:
`address`, `certificate`, `timeout`, `connection`. A name that doesn't exist and one that leads to a
private address both give `address`. Otherwise someone could find out which names the
internal network has. The other reasons only appear for allowed addresses. What the receiver
wrote is never shown.

## Decision 11: managing them

Our own operations below `/rest/gidora/1/webhook`, for server administrators with a session or a
token. There can be 50 webhooks. A change sends only what changes. `takeOver` makes the caller the owner. Changing
other things doesn't, so that nobody becomes the owner without noticing.

## What changes

- **Database:** `webhooks` and `webhook_events`.
- **Server:** `internal/events` (the queue, which the packages with changes import),
  `internal/webhooks` (operations, bodies and sender), `internal/outbound` (addresses),
  `internal/search/match.go` (one issue against a query). Reading issues, comments and files
  can now run inside a transaction.
- **Setting:** `GIDORA_WEBHOOK_NETWORKS`.

## What it costs

Measured with 400 edits of a title, one after the other, on a developer's computer with the server, the
receiver and PostgreSQL (two processors) on it. Two rounds, in milliseconds:

| Webhooks | Median | 95th percentile |
|---|---|---|
| none | 15.7 and 17.1 | 20 and 25 |
| one | 16.5 and 15.4 | 23 and 20 |
| ten | 17.5 and 21.9 | 45 and 59 |

One webhook is lost in the noise. With ten, the sender writes and sends ten events for each edit on the same
processors, and that is what slows it down: with ten that pause because nothing answers, the median was 16.7 and 16.0.

## Tests

Every event and its body, rollback, no webhooks, the owner's rights, limited comments, trash, JQL
that matches, stops matching or breaks, signature, no addresses of people, retries, `Retry-After`, order, two
senders, age, turning off, deletion with a waiting queue, refused addresses in every form,
redirects, the test operation, and permissions.

## Left for later

- A page and past deliveries (H2), and webhooks of programs (H4).
- Leaving out limited comments for one webhook.
- Several events in one request, and more than one request at a time for a webhook.
