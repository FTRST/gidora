# Attachments implementation plan

[Design](../../designs/w4-attachments.md)

- [x] Write internal/server/attachments_test.go and extend permissions_test.go.
- [x] Add the migration, three permissions, internal/attachments and the
  `attachment` field in internal/issues/attachments.go.
- [x] Add the setting to cmd/gidora and compose.yaml.
- [x] Add web/src/issues/IssueAttachments.vue, the mock, five translations and
  web/e2e/attachments.spec.ts. Update the documents.

## Review Focus

- HTML or SVG that is named or declared as an image.
- A permission that is lost while a file is uploaded.
- An upload that stops halfway, and the leftovers of a stopped server.
- An empty file, a file of exactly the limit, and one byte more.
- Names with quotes, line breaks, folders and right-to-left marks.
- Someone outside the project who guesses an ID.
