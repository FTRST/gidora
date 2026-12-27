# N9 Notifications while the app is open, and on devices

[Issue 152](https://github.com/occupysaas/gidora/issues/152) · [Plan](../superpowers/plans/2026-12-26-live-notifications.md) · [Guide](../notifications.md)

## Why

A notification showed up to a minute late, and reading it in one tab left the others as they
were. And nobody hears anything while Gidora is closed, except by email.

## While the app is open

### Decision 1: an event says that something changed, never what

`GET /rest/gidora/1/news` is a stream of server-sent events. There are two: `news`, after
which the page reads the count and the list again as before, and `beat` every 25 seconds.
Sending the notifications themselves would need every privacy check a second time, in a
place where access can end while the stream goes on.

WebSockets would work too, but need a library or much code of our own, and nothing has to
travel to the server. Asking more often would cost more the more people there are.

### Decision 2: PostgreSQL carries the news

Triggers call `pg_notify` with the account's ID and nothing else, in the transaction of the
change. So nobody hears of what was rolled back, and no place in the code can be forgotten.
They cover:

- new, changed, read, unread and deleted notifications, also those that go away with a
  comment, an issue or a project, or because a comment was limited
- a project that goes to the trash or comes back
- people who join or leave a project or a group
- sessions that are deleted

Not covered are other ways to lose or get access: a group's role in a project, permission
schemes, security levels and administrator rights. There the number is right after the next
event, when the tab is opened again, or after ten minutes at most. Nothing is shown that
shouldn't be, because every read checks access.

Transactions with a `NOTIFY` commit one after the other. That is fine for the few that make
notifications.

Each process has one connection of its own that listens. When it breaks, the process
connects again and then tells everyone to read again, spread over five seconds. Until a
process has listened for the first time, it refuses streams.

### Decision 3: one stream for each browser

Over HTTP/1.1, browsers open about six connections to a server, and all tabs share them. So
a Web Lock chooses one tab that listens, and a `BroadcastChannel` tells the others. When
that tab closes, the lock goes to the next one. Both are named after the account.

A tab counts as connected while it hears something at least every 60 seconds. Otherwise, or
without these features, it asks each minute while it is visible, as before. Browsers have
Web Locks only on HTTPS and on the same computer. A connected tab also asks every ten
minutes, for what the triggers don't cover.

After a broken connection the tab waits 1 to 2 seconds, then twice as long each time, up to
five minutes. The wait is random, so that a restart doesn't bring everyone back at once.
After a refusal it waits for 2.5 to 5 minutes and asks each minute in between.

### Decision 4: limits

An account can have 10 streams and a process 5,000. Beyond that the answer is 429 or 503,
and the browser falls back. Refusing the new one is better than ending an old one: two
browsers would otherwise take the place from each other all the time.

Each stream has room for one waiting event. More news doesn't pile up, because reading once
is enough, and at most one event a second goes out. Whoever tells never waits. A write that
takes longer than 5 seconds ends that stream.

A stream takes about 30 kB: a process with 5,000 of them went from 42 to 187 MB, and to 196
MB after a minute of beats. All 5,000 got their first event within five seconds, and the
process stopped 0.1 to 0.2 seconds after being asked to. Each beat is one short query, so
5,000 streams are 200 queries a second.

### Decision 5: a stream ends with its session

Before each event, and so at least every 25 seconds, the server checks the session again.
Deleting a session is news for its account, so signing out, a new password and deactivation
end the stream at once. Expiry shows with the next beat. API tokens can't open a stream.
Sessions have a fixed end, so a stream doesn't keep one alive.

When the server stops, all streams end first, so they don't hold it up. There is no write
timeout that they could run into. `Cache-Control: no-transform` keeps proxies from
compressing them, and the [guide](../notifications.md) says what else a proxy needs. The
content security policy stays the same: `default-src 'self'` allows the stream and the
service worker.

### Decision 6: a quiet page

The number on the bell changes without a sound and without moving anything. Screen readers
hear "You have new notifications" politely, at most once in ten minutes. The list marks what
was read elsewhere but never inserts, removes or regroups anything: new ones wait behind the
button that was already there. For that, events that were unread together when they loaded
stay together.

## On devices

### Decision 7: off until an administrator turns it on

Web Push goes through a service of the browser's maker. It can't read the text, but learns
that this server sends something to this browser, and when. No other part of Gidora contacts
anyone by itself, so an administrator decides, on a page that says this. Then each person
presses a button in each browser. Loading a page never asks for permission.

Turning it off stops everything that waits. The devices stay on the list and work again when
it is turned on.

### Decision 8: what an alert says

The issue key and the kind of event, in the person's language: "DEMO-12 – Someone mentioned
you". No title, comment or name, because it can appear on a locked screen. The key is what
makes it useful. The text is padded, so its length doesn't give away the kind. Pressing it
opens the issue in a new tab, or goes to one that shows it already. Using any other open tab
could lose what someone is writing there.

### Decision 9: when one is sent

For events that the person chose to hear about outside the app, in general or for the
project: the choice "all", as for email. "Only in the app" means neither. So there is one
set of choices and not two that could disagree. The switch that stops emails doesn't affect
devices, which have their own.

It waits ten seconds, in which reading the notification cancels it. In quiet hours nothing
is sent, and it isn't made up for later: a phone that shows ten old alerts in the morning
helps nobody. The daily summary is only for email.

Just before sending, one query checks everything again: access to the issue and the comment,
unread, choice, active account, session.

### Decision 10: a device belongs to a session

The database deletes a device together with its session. So signing out, a new password and
deactivation end alerts without any code for it, and expiry counts at once. Signing in again
in a browser also drops the device of the session that it had. The alternative, a device of
the account that outlives the session, would send alerts to a browser where the person can't
sign in any more.

Sessions end after 30 days, or 12 hours if a provider decides about groups. When the same
person signs in again in the same browser, the app registers it again without asking: nobody
turned it off. After signing out, or if someone else signs in, the browser's subscription is
cancelled, which also drops what the service still holds.

An account can have 10 devices. The name, such as "Firefox, Linux", comes from the browser.

### Decision 11: the server's key

The key pair (RFC 8292) is made when an administrator first turns this on, and kept in the
database. One statement stores it only if there is none, so two processes agree. The
environment is for secrets that someone else gave out. This one nobody has to know, and a
second place would only be one more to lose.

Subscriptions belong to the key. A new database has neither the key nor the devices, so
everyone turns alerts on again. If only the key is replaced by hand, the services refuse every
alert, which the log shows, and each device must be removed and turned on again.
Someone who has a copy of the database could send alerts to the devices in it until those
devices are removed or subscribe anew.

### Decision 12: the address comes from the browser

So anyone who is signed in can make the server send a request somewhere. Allowed is only
https on port 443, with a name instead of an IP address. The check that counts is on the
address that is really being connected to, after the name was looked up, and only public
ones pass. Private, loopback, link-local, shared, reserved, mapped and translated addresses
don't. No redirect is followed, a try may take 5 seconds, and the answer's body isn't read.
People never see what the other side answered, and the log has the status but not the
address, which is a secret.

The Jira import has a similar check for files. It allows more ranges and follows redirects,
so it wasn't reused.

A list of known services would be stricter, but would keep out other browsers.

### Decision 13: sending

A row for each notification and device waits in `push_queue`, written in the transaction of
the event. A sender locks the person, takes up to ten rows and puts them two minutes ahead
before it sends. So another process leaves them alone, and if this one dies they are tried
again. A sent row is deleted. If a process dies between sending and deleting, the alert is
sent twice, but the second one replaces the first on the screen.

- 404 and 410: the device is gone and gets deleted.
- 429, 5xx and no connection: again after 30 seconds, 2 and 8 minutes, or when the service
  says.
- Anything else, also a refused address: dropped and logged.

After an hour nothing is sent any more, and the service gets the rest of that hour as the
time to keep it. Eight senders work side by side, so one slow service doesn't hold up
everyone.

### Decision 14: the service worker

It shows an alert and opens the issue. It has no cache and no `fetch` handler, so it can't
serve an old app. A new version takes over at once.

## What changes

- **Database:** triggers for news, `push_settings`, `push_devices`, `push_queue`.
- **API:** `/rest/gidora/1/news`, `/devices`, `/device-settings`, and `push` in the session.
- **Server:** `internal/push` encrypts, signs and connects. `internal/notifications` has the
  streams and the sender. `internal/auth` lends handlers the session.
- **Web:** `live.ts`, `device.ts`, a section on the account page, a page for administrators,
  `push-worker.js`. The choices and quiet hours also appear on a server that has no email.

## Tests

Server: who hears what, sessions that end, limits, a listener that breaks, stopping. The
values of RFC 8291, addresses that are refused, what an alert says, quiet hours, choices,
lost access, retries, gone devices, two senders, signing out. Browser: a notification that
appears by itself, two tabs, fallback, turning a device on and off with a made-up
subscription, three languages with axe at 320 pixels.

A headless browser has no push service and refuses notifications, so the browser tests make
up both. No test covers a real delivery.

## Left for later

- Phones that allow alerts only for installed apps: Gidora can't be installed yet.
- Taking an alert off the screen when it is read elsewhere.
- Servers that reach the internet only through a proxy, or through NAT64.
- Live boards and issues. The same stream could tell of them.
