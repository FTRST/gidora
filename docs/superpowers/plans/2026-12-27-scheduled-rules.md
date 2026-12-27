# Scheduled rules implementation plan

[Design](../../designs/m3-scheduled-rules.md)

- [ ] Add internal/server/scheduled_rules_test.go and web/e2e/scheduled-rules.spec.ts.
  Assert 400 for bad schedules, 403 and 404 for access, one comment per match,
  ordered keys, visible counts, cancellation, chains and a limit warning.
- [ ] Extend api/overlay.json with AutomationSchedule (days, time, timeZone),
  nextRun, limited, total and keys. Regenerate types. Add the scheduled_rules
  migration in internal/store/migrations. Existing rules have no schedule.
- [ ] Share clock logic in internal/notifications/schedule.go. In internal/search/match.go
  add ProjectMatches using the existing builder. Check the two clock changes and order.
- [ ] In internal/automation/automation.go validate and save schedules and handle
  trials. In schedule.go and run.go queue due matches once under the project lock.
  Assert two workers and a restart cannot replay work.
- [ ] Update web/mock/automation.ts, web/src/app/dates.ts and web/src/automation/
  rules.ts, RuleDialog.vue, RuleSchedule.vue, RuleTrial.vue, RuleRuns.vue,
  RulePage.vue and RulesPage.vue. Translate in web/src/locales/{en,de,fr,pt-BR,he}.json.
  Check the dialog and saved rule at 320px with axe.
- [ ] Update docs/automation.md, docs/compat/decisions.md, docs/known-gaps.md and
  CHANGELOG.md. Run formatting, vet, type, UI, locale and build checks. Tests run in CI.

## Review Focus

- Missing and repeated hours, duplicate days, unknown zones, empty or hidden JQL.
- A project in the trash, hidden matches, ties and issue 101.
- A stop between issues, an edit during a run, two servers and a lost permission.
- Conflicting edits of event and schedule, long zone names and Hebrew punctuation.
