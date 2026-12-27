# Rule messages implementation plan

- [ ] Start with internal/server/rule_messages_test.go and web/e2e/rule-messages.spec.ts.
  Assert self delivery once, access checks, limits, silent trial, host visibility,
  admin takeover, restart and permanent failure. Check width and axe in three languages.
- [ ] Extend AutomationAction, AutomationTrial, AutomationRun and notification shapes
  in api/overlay.json and regenerate. Add rule_messages.sql in internal/store/migrations
  for inbox text, project usage and automation_requests.
- [ ] Add keys in internal/rules/actions.go. In internal/automation/{automation,check,run,schedule,messages,requests}.go
  check parameters and rights, redact reads, queue in carryOut and send after commit.
  Wire internal/server/server.go to internal/webhooks/{webhooks,send,body}.go for
  address checks, current body, signature and retries.
- [ ] In internal/notifications/{notifications,settings,email}.go insert visible
  recipients, queue alerts, expose and quote the message. Check settings again at send.
- [ ] Update web/src/workflows/{actions.ts,ActionEditor.vue}, web/src/automation/{rules.ts,RulePage.vue,RuleTrial.vue,RuleRuns.vue},
  account choices, inbox, web/mock/{automation,notifications,data}.ts and five locales.
  Verify mock responses omit secrets even on edits.
- [ ] Update docs/automation.md, docs/compat/decisions.md, docs/known-gaps.md and CHANGELOG.md.
  Format, vet, type check, check UI and locales, build both targets and review.

## Review Focus

Null characters, nested braces, hidden issues, departed members, changed addresses,
query strings in errors, concurrent workers, stale claims, deleted issues, trash and
restore, multiple requests per run, narrow screens and Hebrew punctuation.
