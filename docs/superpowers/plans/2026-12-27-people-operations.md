# A23 implementation plan

1. Write HTTP cases in internal/server/people_operations_test.go for the design table.
   Assert 404 for hidden contexts, 403 for denied writes and unchanged data after failure.
2. Select operations in api/operations.json and adapt nulls and synchronous 204 in
   api/extract.mjs. Regenerate. Classify scopes in internal/auth/oauth_scopes.go
   and writes in internal/server/administration_test.go.
3. Register in internal/server/server.go. Add directory and preference handlers in
   internal/users/operations.go and internal/users/users.go,
   share mail scheduling in internal/notifications/when.go, permission lists in internal/server/permissions.go
   and actor replacement in internal/projects/roles.go and internal/access/access.go.
4. Add pages and partial changes in internal/schemes/security_operations.go.
   Share saveLevels and switchSecurity in internal/schemes/security_write.go.
5. Mirror responses in web/mock/handlers.ts, web/mock/peopleOperations.ts,
   web/mock/permissions.ts, web/mock/server.ts and web/mock/security.ts with examples
   in web/mock/server.test.ts. Update CHANGELOG.md, docs/known-gaps.md and docs/compat/decisions.md.
6. Format, vet, type check, check UI and locales, build both ends and review the diff.

## Review Focus

Email prefixes, NUL, former keys, inactive users, archived issues, mixed permissions,
group roles, empty replacements, omitted versus null IDs, cross-scheme levels,
concurrent saves, hidden projects and route overlaps.
