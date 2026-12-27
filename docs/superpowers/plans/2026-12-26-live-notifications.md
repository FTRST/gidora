# Live notifications: implementation plan

**Spec:** [N9](../../designs/n9-live-notifications.md)

**Architecture:** Triggers send `NOTIFY gidora_news, <account>`. `notifications.Live` listens on
one connection and wakes the streams of that account. Alerts wait in `push_queue`, and
`notifications.Alerts` sends them through `internal/push`.

## Review Focus

1. A session that ends while its stream or its alert is under way.
2. News that arrives between connecting and the first event, and while the listener is away.
3. Stopping the server with open streams, also one that doesn't read.
4. An endpoint that names, resolves to or redirects to a private address.
5. Two senders, a crash after sending, a service that is slow or always fails.
6. A comment that becomes limited, or a project that is left, in the ten seconds before sending.
7. Two people in one browser, with and without signing out.
8. A tab that is hidden, asleep, or the only one with the lock.
9. Rows that are read elsewhere while someone reads the list.

## Tasks

- [x] **1 Storage and contract.** Migration, `api/overlay.json`: `getNews`, `getDevices`,
  `setDevice`, `removeDevice`, `getDeviceSettings`, `setDeviceSettings`, `Session.push`.
- [x] **2 Session.** `internal/auth/session.go`: `RequireSession(func(w, r, User, Session) error)`,
  `Session.Hash`, `Session.Lasts() (bool, error)`. `startSession` drops the old device.
- [x] **3 Streams.** `internal/notifications/live.go`: `Live{DB, PerAccount, Total}`, `Run(ctx)`.
  Test `internal/server/news_test.go`: only the right account hears; reading, trash, limited
  comment and leaving are news; 401, 403, 429, 503; sign-out, password, deactivation and
  expiry end it; a killed listener comes back and tells everyone; `Run` ending ends streams.
- [x] **4 Push.** `internal/push`: `Device.Check`, `NewKey`, `ReadKey`, `Send`,
  `Transport`. Test `push_test.go`: the result of RFC 8291 section 5, a signature that verifies, each
  kind of refused address, no connection to loopback by name, no redirect.
- [x] **5 Alerts.** `internal/notifications/devices.go` (operations) and `alerts.go` (sender):
  `Alerts{DB, Site, HTTP, Now}`, `SendDue(ctx) error`. `Send` fills the queue.
  Test `internal/server/devices_test.go`: text without title or name, read, choices, quiet
  hours, lost access, limited comment, 404, 410, 429, 400, too old, two senders, sign-out, a second person,
  ten devices, administrators only, API tokens refused.
- [x] **6 Start and stop.** `cmd/gidora/main.go`, `server.Config.Live`.
- [x] **7 Web, live.** `web/src/notifications/live.ts`, `count.ts`, `NotificationBell.vue`,
  `NotificationsPage.vue`. Tests `live.test.ts`, `count.test.ts`, `web/e2e/live-notifications.spec.ts`.
- [x] **8 Web, devices.** `web/public/push-worker.js`, `web/src/notifications/device.ts`,
  `DeviceSettings.vue`, `web/src/account/DeviceList.vue`, `choices.ts`, `EmailSchedule.vue`,
  mock server, five languages. Test `web/e2e/devices.spec.ts`.
- [x] **9 Documents.** Guide, README, changelog, known gaps, decisions.
- [x] **10 By hand.** A real server with two browsers, memory of open streams.
