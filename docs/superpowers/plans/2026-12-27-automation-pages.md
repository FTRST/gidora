# Page to manage rules: implementation plan

**Spec:** [M2](../../designs/m2-automation-pages.md)

**Architecture:** Two pages in `web/src/automation` use the operations of M1, and `getAutomationFields` for the
lists. The editor of actions is the one of moves.

## Review Focus

1. What someone typed is lost: 409, a deleted rule, a failed request, an action that isn't in the list yet.
2. Taking over without having read it: turning on, saving, saving after a 409.
3. An empty condition in place of a hidden one, which would let the rule act on every issue.
4. Hints at hidden issues in the log, its counts and its texts. Names of fields of other projects in the lists.
5. The answer of a request for another project or rule that arrives late.
6. A status, field, choice or person that is gone, in the texts and in the editor.
7. The trial of a rule that was changed meanwhile.
8. Actions of moves: they must look and work as before.
9. Long names at 320 pixels, and English text from the server in Hebrew.
10. The focus after an action is moved, a dialog closes or a button goes away.

## Tasks

- [x] **1 Contract.** `api/overlay.json`: `AutomationField` (`id`, `name`, `kind`, `options`), `getAutomationFields`.
- [x] **2 Server.** Test `internal/server/automation_fields_test.go`: 401, 403, 404, only fields on an edit form, none
  from the trash or another project, choices of this project. Then `internal/automation/fields.go`: `Service.fields`,
  `issues.CanSet(field string) bool`.
- [x] **3 Mock.** `web/mock/automation.ts`: `getAutomationFields`. Example in `web/mock/server.test.ts`.
- [x] **4 Actions.** Test in `web/src/workflows/actions.test.ts`: the new actions as drafts and back, errors. Then
  `actions.ts` (`ActionNames.rule`, `What` with `move` and `comment`) and `ActionEditor.vue`.
- [x] **5 Drafts.** Test `web/src/automation/rules.test.ts`, then `rules.ts`:
  `changes(before, now)` and `rebase(before, mine, theirs)`.
- [x] **6 Shared parts.** `web/src/issues/ChangeItems.vue` out of `IssueHistory.vue`. `IssuePicker.vue` with `project`.
- [x] **7 Pages.** `RulesPage.vue`, `RulePage.vue`, `RuleDialog.vue`, `RuleState.vue`, `RuleTrial.vue`, `RuleRuns.vue`.
  Routes, link, five languages.
- [x] **8 Browser tests.** `web/e2e/automation-pages.spec.ts`. They run in GitHub Actions, not here.
- [x] **9 Documents.** Guide, changelog, known gaps, decisions.
- [x] **10 By hand.** A real server and a browser, in German and Hebrew and at 320 pixels.
