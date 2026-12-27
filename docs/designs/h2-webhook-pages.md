# H2: Page to manage webhooks

[Issue 209](https://github.com/occupysaas/gidora/issues/209) · [Plan](../superpowers/plans/2026-12-26-webhook-pages.md) · [Guide](../webhooks.md)

## Why

[H1](h1-webhooks.md) sends events, but only someone who calls the API can set a webhook up. When a
receiver says that nothing arrived, nobody can look up what was sent.

**Done means:** a server administrator adds, tests, changes, turns off and deletes webhooks in the
web app, reads in plain words what is wrong and what to do, sees the last deliveries, and sends one again.

## Decision 1: a list, and a page for each webhook

`/people/webhooks` lists them with their state, the last try and what waits. It is linked from
People like the other server settings. `/people/webhooks/{id}` has everything about one: its settings, buttons and
deliveries. Everything on one page would be simpler to find, but with ten webhooks and a hundred
deliveries each it would be unreadable, and nobody could send a link to one of them.

Adding and editing share one dialog. It has five fields, so it doesn't need a page.

- The dialog for a new webhook says first that everything an administrator can see is sent, also from
  private projects and limited comments.
- Events are in five groups, in words, with the technical name below, because that is
  what the receiver's program looks for.
- JQL uses the field of the search page with its suggestions. What is wrong with a query is shown
  as the server says it, in English, as in the search.
- Saving sends only what was changed. So two administrators who change different things don't undo
  each other's work.
- Turning a webhook off drops what waits. The page asks first if something does.
- Taking over is a button beside the explanation that events are then sent with your rights.

## Decision 2: secrets

A new webhook gets a random secret unless the person chooses to type one or to go without. **The
browser makes it**, 32 random bytes in hex. The server would need an operation for it and would have
to answer with a secret, which H1 rules out. It is shown once after saving, with a copy button.
Afterwards the page says only whether there is one.

Replacing and removing a secret are buttons of their own, not part of editing. An empty field in the
edit dialog could mean "leave it" or "remove it". Both say that the receiver must
change at the same moment, because there is no time in which two secrets work.

## Decision 3: what a delivery keeps

One row for each try: kind of event, identifier, when it happened, when it was tried, how long it took, the
status or problem, the number of the try, and the IDs that the queue had. **No body, no names, and
nothing that the receiver answered.**

| | Without the body (chosen) | With the body |
|---|---|---|
| What the page shows | Which event, about what, and what came of it | Also exactly what was sent |
| Issue data at rest | None | Descriptions and limited comments, for days, beyond their deletion |
| Send again | Written again, with the owner's rights now | An old copy could bring back what was deleted or hidden |

The price: the page can't show what was in a request. Whoever needs that looks at the receiver. And
what was deleted can't be sent again, because its text is gone.

- **What it was about** is looked up when someone opens the page, with what that person can see. If it is
  gone, in the trash or hidden, only its ID is left, whichever it was.
- **The answer of the receiver** stays unknown, as decided in H1. It could show what is in the internal
  network.
- The test isn't listed. Its result is on the screen of the person who asked.
- An event for which nothing was sent isn't listed either: left out by the JQL, invisible to the owner, or
  dropped after waiting too long. `lost` counts the last kind.

**How long:** seven days, and the last 100 for each webhook. That is enough to look into yesterday's
problem. They go with the webhook.

## Decision 4: send again

It puts the event back at the end of the queue with the same identifier. The sender does the rest, so all
of its rules stay: the owner's rights and JQL now, order, eight tries, the pauses.

- `timestamp` stays the time when it happened. But the event counts as new for the limit of
  two days, or one from last week would be dropped at once.
- `X-Atlassian-Webhook-Retry` goes on counting. A receiver that remembers identifiers may ignore
  the event if it has taken it before. A new identifier would hide that it is the same event.
- **It arrives after newer events of the same issue.** The issue in it is how it is now, so the receiver
  doesn't end with an old state. Only the changelog is old.
- Refused with 409 and a reason: the event still waits, the webhook is off, its owner lost their rights, the JQL no
  longer works, or there is nothing left to write. The last is found by writing the event once, before
  anything is locked, and throwing the text away. Otherwise the person would hear
  "done" and nothing would arrive.

Only the last try of each event offers it.

## Decision 5: cleaning up

- Each try removes what is beyond the last 100 of its webhook, in the transaction that records it. It
  touches one webhook, which the sender has claimed anyway.
- Once an hour one sender removes what is older than seven days, 500 rows at a time. The page
  leaves them out before that.

Nobody who edits an issue touches this table. Without webhooks it is empty.

**Locks:** the webhook first, then its events and deliveries, as in H1. Recording takes `FOR KEY SHARE` on
the webhook, so a try that ends while the webhook is being deleted leaves nothing behind.

## What changes

- **Database:** `webhook_deliveries`; `webhook_events` gets `happened_at` and `earlier`.
- **API:** `getWebhookDeliveries` (paged) and `sendWebhookAgain`, both for server administrators.
- **Server:** `internal/webhooks/deliveries.go`, and the sender records what came of each try.
- **Web:** `web/src/webhooks`, two routes, a link on People.

## Tests

Server: what is recorded for success, refusal and a failed connection; nothing from the body, the address or the
answer; names only while visible; permissions; paging; both limits; deletion; sending again after
success, twice, for deleted things, without rights, while off, a week later, and its place in the
order. Browser: add with each kind of secret, edit, test, turn off and on, take over, delete,
deliveries, send again, failures, width and accessibility.

## Left for later

- Showing the body of a request.
- A reason for each event that was dropped.
- Sending many events again at once.
- Two secrets for a while, to replace one without a gap.
