# Quiet Notifications Implementation Plan

**Goal:** People choose when emails arrive and what they hear about in a single project.

**Architecture:** `internal/notifications/schedule.go` turns settings and moments into "send now" or "wait until". The sender in `email.go` applies that to the rows in `notifications`, which stay the queue. `internal/mail` learns to write several issues in one message. The account page gets two sections.

**Spec:** `docs/designs/n7-quiet-notifications.md`

## Global Constraints

- Never run test suites locally. No new dependencies. Every text in five languages.
- SQL that reads issues contains `VisibleIssue(`, SQL that reads notifications `VisibleComment(`, or is listed with a reason in the source test.
- Lock the person first, then their notifications.

## Review Focus

1. A summary or its count that gives away an issue or comment after access is lost.
2. Two senders for one person, and a new event while a summary is being sent.
3. Failures: the pause grows, and the summary isn't put off until the next day.
4. Changing settings at any moment: nothing lost, nothing twice.
5. Skipped and repeated hours, quiet hours past midnight, zones 14 hours ahead.
6. A daily time inside the quiet hours: still one summary each day.
7. Something held for almost a day must not be too old when it is due.
8. Someone else's `timeZone`.

## Tasks

- [x] **1 Times.** `schedule.go`, `schedule_test.go`.
  `func (s schedule) when(oldest, last, now time.Time) time.Time` and
  `func (s schedule) afterQuiet(t time.Time) time.Time`.
- [x] **2 Storage and contract.** Migration, `api/overlay.json`, generated files.
- [x] **3 Summary message.** `Message.Groups` and `Message.More` in
  `internal/mail/message.go`, test in `mail_test.go`: order, names with markup, Hebrew.
- [x] **4 Sender.** `Emails.Now`, `claim`, `message` and `release` in `email.go`.
  `internal/server/quiet_notifications_test.go`.
- [x] **5 Settings.** `GET` and `PUT /email-schedule` in `when.go`, project settings in `settings.go`,
  `choice(account, project, kind)` in `Send` and `message`, `timeZone` in `internal/auth`.
- [x] **6 Web.** `EmailSchedule.vue`, `ProjectNotifications.vue`, `choices.ts`, mock, locales,
  `web/e2e/quiet-notifications.spec.ts`.
- [x] **7 Documents.** Email guide, known gaps, decisions, changelog.
