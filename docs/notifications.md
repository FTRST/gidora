# Notifications

[Email](email.md) has its own guide. This one is about pages that are open, and about alerts
on devices.

## While Gidora is open

New notifications appear within a second or so, and what someone reads in one tab is read in
the others. For this, each browser keeps one connection open to `/rest/gidora/1/news`. When
that isn't possible, pages ask once a minute instead, and nothing else changes.

A proxy in front of Gidora must

- pass on that address at once, without collecting (buffering) or compressing the answer
- allow at least 60 seconds without data. Gidora sends something every 25 seconds.
- use HTTPS, which browsers need for sharing one connection between tabs

HTTP/2 between browser and proxy is a good idea, but not needed.

Each connection takes about 30 kB of memory and one open file. A process accepts 5,000, and
10 for each account. Allow it enough open files, such as with `ulimit -n 10000`.

Gidora hears of changes through its own connection to PostgreSQL. `GIDORA_DATABASE_URL` must
lead to the database itself, or to a pooler that gives each client a connection for the
whole session. One that shares connections between transactions loses the news, and then an
open page can be ten minutes behind.

## Alerts on devices

A browser can show an alert while Gidora is closed, such as "DEMO-12 – Someone mentioned
you". Titles, comments and names are never in it.

This is off at first, because the alerts go through a service of the browser's maker. It
can't read them, but learns when this server sends something to which browser. To allow it,
an administrator opens **Account → People → Alerts on devices**. After that each person can
press **Turn on in this browser** on their account page.

- The site needs HTTPS. Set `GIDORA_URL` to its address, which also tells the services whom
  to contact.
- The server must reach the internet on port 443 directly. It connects only to public
  addresses.
- Alerts follow the choices "In the app and on devices" and "Only in the app", also for
  single projects. In quiet hours nothing is sent, not even later.
- They end when someone signs out in that browser, gets a new password elsewhere or is
  deactivated. When a session just expires, they go on after signing in again there.
- An alert that can't be delivered is tried up to four times within an hour. The log has the
  reasons.

The key that signs alerts is in the database, in `push_settings`. With a new database, or
another key, everyone has to turn alerts on again. Keep backups private: whoever has one
could send alerts to the devices in it.
