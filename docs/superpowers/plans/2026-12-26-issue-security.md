# Issue security implementation plan

[Design](../../designs/p7-issue-security.md)

- [ ] Write internal/server/issue_security_test.go and web/e2e/security.spec.ts.
  Assert missing and hidden answers agree, then read the same issue as a member.
- [ ] Add operations in api/operations.json and api/overlay.json. Extend the scheme
  in api/extract.mjs and regenerate.
  Add the issue_security migration and internal/access/security.go.
  VisibleIssue(alias, viewer) must accept a parameter or a recipient column.
- [ ] Add internal/schemes/security.go and security_write.go. Wire internal/server/server.go.
  Test version conflicts and rollback on incomplete mappings.
- [ ] Update internal/issues/issues.go, security.go, fields.go and screens.go.
  Reject invalid final membership. Check history after loss of access.
- [ ] Add internal/server/issue_security_sql_test.go to guard queries and watcher_ids.
  Update internal/search/resolve.go and sql.go, internal/notifications/notifications.go
  and email.go, internal/attachments/attachments.go, internal/comments/comments.go,
  internal/users/users.go, internal/boards/sprints.go and internal/server/permissions.go.
  Assert counts, watcher lists, files and notifications follow access changes.
- [ ] Update web/mock/handlers.ts, data.ts and security.ts, web/src/permissions/SecurityPage.vue,
  ProjectSecurity.vue, web/src/issues/IssueDialog.vue and IssuePage.vue.
  Check five languages, narrow layouts and accessibility.
- [ ] Review the diff, format, vet, type check and build. Leave tests for CI.

## Review Focus

- Former keys, hidden anchors, mixed ranks and a sprint with only hidden issues.
- A level named like an ID, a removed group and a nonmember lead.
- Null versus missing fields, a stale default and a simultaneous reassignment.
- Access lost between file pieces or before email delivery.
