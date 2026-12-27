# Rules in the server: implementation plan

**Spec:** [M1](../../designs/m1-automation-rules.md)

**Architecture:** `events.Queue` adds rows to `automation_events` in the transaction of a change.
`automation.Service` answers the operations, and its `Run` takes the oldest event of a project that nobody
else has locked. In one transaction it checks the rule's person, the actions and the condition, carries out the actions
through `issues.Service.Perform` and `comments.Service.AddIn`, writes the log and deletes the event.

## Review Focus

1. A person who is demoted, deactivated or loses the project between the event and the run, or in the
   middle of a run by an action of their own rule.
2. A limited comment, a security level or a history entry about a hidden link that starts a rule.
3. What answers tell about hidden issues or JQL: log, totals, problems, trials, names of rules.
4. A failed action after others that worked: nothing stays, no notification, no webhook.
5. Two workers, a restart in the middle, an event that always fails beside other projects.
6. Rules that start each other or themselves, and many actions that start many rules.
7. Statuses, fields, choices and people that go away. Projects in the trash.
8. A save that takes over what the person hasn't seen.
9. A second connection taken inside a transaction, which can lock up the pool.

## Tasks

- [x] **1 Storage.** Migration with the three tables and `rule_id`.
- [x] **2 Queue and chain.** `internal/events/rules.go`: `ByRule(ctx, event, chain) context.Context`,
  `Rule(ctx) int64`. `Queue` calls `startRules`. `RecordAll` and `AddComment` store the rule.
- [x] **3 Shared code.** `rules.Action.Check()`, `rules.MoveTo`, `rules.Comment`.
  `issues.Service.Perform(r, tx, u, action) error`, `comments.Service.AddIn(r, tx, u, comment) error`,
  `search.Check` and `search.Match` take the person.
- [x] **4 Contract.** `api/overlay.json`: `getAutomationRules`, `createAutomationRule`, `getAutomationRule`,
  `changeAutomationRule`, `deleteAutomationRule`, `getAutomationRuns`, `tryAutomationRule`.
- [x] **5 Operations.** `internal/automation/automation.go`, `check.go`. Test
  `internal/server/automation_test.go`: 401, 403, 404, bad input, 20 rules, version, taking over, hidden JQL.
- [x] **6 Runner.** `internal/automation/run.go`: `Service.Run(ctx)`, `Service.RunDue(ctx) error`. Test
  `internal/server/automation_runs_test.go`: events, actions, reasons to stop, rollback, chains, two
  workers, privacy, trash, trials.
- [x] **7 Mark.** `history` with `historyMetadata`, comments with `automation`. Tests for administrators
  and others.
- [x] **8 Start.** `cmd/gidora/main.go`, `server.Config.Automation`.
- [x] **9 Web.** Mock server with the operations, `IssueHistory.vue`, `IssueComments.vue`, five
  languages, `web/e2e/automation.spec.ts`.
- [x] **10 Documents.** Guide, changelog, known gaps, decisions.
- [x] **11 By hand.** A real server and a browser.
