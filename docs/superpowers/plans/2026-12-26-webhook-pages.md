# Page to manage webhooks: implementation plan

**Spec:** [H2](../../designs/h2-webhook-pages.md)

**Architecture:** `webhooks.Service.finish` records each try in `webhook_deliveries`. Two operations
read them and put an event back into `webhook_events`. The pages in `web/src/webhooks` use these and
the operations of H1.

## Review Focus

1. A name of an issue, sprint or project in the list for someone who can't see it, or after it went to the trash.
2. Secrets, addresses, bodies or answers of receivers in rows, answers and logs.
3. Sending again twice at once, while the event still waits, or while it is being sent.
4. An event older than two days that is sent again.
5. A webhook deleted, turned off or claimed by another sender while a try is on its way.
6. A second connection taken inside a transaction, which can lock up the pool.
7. The clock of tests and of the database.
8. A random secret that is lost because saving failed, or shown although saving failed.
9. An edit dialog that sends more than what changed.
10. Long names and addresses at 320 pixels, and Latin names in Hebrew.

## Tasks

- [x] **1 Storage.** Migration: `webhook_deliveries`, `webhook_events.happened_at`,
  `webhook_events.earlier`.
- [x] **2 Contract.** `api/overlay.json`: `WebhookDelivery`, `WebhookDeliveries`,
  `getWebhookDeliveries`, `sendWebhookAgain`. Mock server and its examples.
- [x] **3 Tests of the server.** `internal/server/webhook_deliveries_test.go`: the server part of the spec's list.
- [x] **4 Recording and cleaning.** `internal/webhooks/send.go`: `answer.took`, `job.about`, `job.earlier`,
  a row in `finish`, `Service.Forget(ctx) error` once an hour from `Run`.
- [x] **5 Operations.** `internal/webhooks/deliveries.go`: `deliveries`, `again`.
- [x] **6 Tests of the pages.** `web/e2e/webhooks.spec.ts`.
- [x] **7 Pages.** `web/src/webhooks/`: `webhooks.ts` (events in groups, texts of states and tries),
  `WebhooksPage.vue`, `WebhookPage.vue`, `WebhookDialog.vue`, `SecretDialog.vue`, `SecretChoice.vue`, `NewSecret.vue`,
  `WebhookDeliveries.vue`. Routes, link, five languages.
- [x] **8 Documents.** Guide, changelog, known gaps, decisions.
- [x] **9 By hand.** A real server with a receiver, in a browser, in German and Hebrew and at 320 pixels.
