# M4 Rules that send messages

[Issue 208](https://github.com/occupysaas/gidora/issues/208)

## Why

Tell the people following an issue about a deadline, or ask another system to act,
without writing a public comment or giving a rule more rights than its owner.

## Decisions

Keep M1's ordered actions, checks on save, trial and run, and rollback on failure.
Neither action changes an issue or starts another rule.

- **Tell people** uses the inbox. Sending mail directly would bypass choices,
  quiet hours and the second check of access. Include the owner. Combine assignee,
  reporter, watchers, project members and project groups once per action. Groups
  have stable IDs in the member list. Role names can change so omit those.
- Save the rule name, project key and plain text at the action. Expand only the
  key, summary, status and link once. A trial says people would be told without
  disclosing watches, choices or security level membership. Limit the template
  to 1,000 characters. Budget up to 100 distinct targets per action and 1,000
  per project in a rolling hour, before private filters. This allows ten full
  actions without making the budget a way to test who can read an issue.
  Refuse a whole run over budget so nobody is picked by chance.
- **Send a web request** requires a server administrator, including for trials,
  edits and takeover. Any project administrator can stop or delete it and see
  the host. Reuse a signing secret only for the same address. Never return it.
- Use a separate durable queue. A webhook has its own owner, filter and failure
  policy. Share its URL check, issue writer, signed POST and retry policy instead.
  Write the current issue as the active administrator on each attempt. Keep a
  stable identifier across retries. Drop waiting work on edit, stop, deletion
  or trash. Count a failed run once even with several requests. Queuing alone
  cannot end a streak of failures.
- Keep M1's lock order. The project lock serializes the budget and queue writes.
  A sender claims work briefly, releases all locks before connecting and takes
  the project lock first to record the result. An attempt already in flight may
  finish. As with webhooks a crash can cause a repeat.

## What changes

Extend the existing rule, trial, run, notification and settings shapes. Show
messages as quoted text with their source in the app and email. Device alerts
give only the kind and issue key. Keep the M2 editor and M3 selection trial.

## Tests

Check private issues, choices, limits, substitutions, rollback, lost rights,
redaction, signing, restart and retries. Check keyboard use, width and accessibility.

## Left for later

Chat integrations, custom payloads and headers, and role selectors.
