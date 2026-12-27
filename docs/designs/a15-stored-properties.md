# A15: Data that programs keep on issues and projects

[Issue 223](https://github.com/occupysaas/gidora/issues/223)

## Why

Programs keep small JSON values next to things in the tracker, as Jira lets them do on issues, comments,
projects, people, boards, sprints and issue types. Gidora has none of these operations yet.

**Done means:** the 32 operations store, read and delete values with the published shapes, only where the
caller can see the thing and, to change them, holds the permission the descriptions ask for; deleting the
thing deletes its data. **Not here:** finding issues by these values; properties of work logs (A9) and
dashboards (R4).

## Decisions

### Tables

**One table for each kind:** `issue_properties`, `comment_properties`, `project_properties`,
`board_properties`, `sprint_properties`, `user_properties` and `issue_type_properties`. Each has the thing's ID as a foreign key with
`ON DELETE CASCADE`, `key` (text), `value` (`jsonb`), `set_by` (who) and `set_at` (when); the thing and the
key are the primary key.

Deleting an issue deletes its properties, and through its comments theirs; a project in the trash keeps its
properties and restore brings them back; deleting it for good removes them with its issues, comments,
sprints and boards; deleting an issue type removes its properties. A board is its project, so `board_properties` points at `projects`, apart from
`project_properties`. One table with a kind and nullable links would need checks and partial indexes to
match these foreign keys, and mix account IDs with numeric ones.

**Keys and values.** A key is 1 to 255 characters, case-sensitive, without control characters. A value is
any JSON value except `null`, of at most 32768 bytes of compact JSON. Setting replaces it and updates
`set_by` and `set_at`; the API shows `key` and `value`. Changes leave `updated`, history and webhooks alone.

### Limits

- At most **100 keys per thing**. The descriptions give no number; 100 is enough for a few programs and
  bounds a thing to about 3 MiB.
- The key and value limits above, and the published bulk limits: up to 10 properties and 10,000 issues in
  `bulkSetIssuesPropertiesList`, up to 100 issues and 10 properties each in `bulkSetIssuePropertiesByIssue`.
- Over a limit answers 400 with a field error: `propertyKey` for the key or the count, `value` for the
  value, and the named field of a bulk body.

### Who may see and change

**Whoever can't see the thing can't see its data.** Reads follow visibility: `access.VisibleIssue` for
issues, `VisibleIssue` and `access.VisibleComment` for comments, `visible_projects` for projects, boards and
sprints, and `visible_users` for people, and the types of visible projects (server administrators see every
type) for issue types. Hidden things answer 404 like missing ones; visible things without permission
answer 403.

- **Issues:** anyone who can see the issue may read its properties; setting and deleting need Edit issues,
  as the published description asks. Properties steer programs, so visibility is not permission to change
  them. In the bulk operations an issue the caller can see but not edit is skipped like a hidden or missing
  one, as the decisions record.
- **Comments:** the author may set one when they can edit the comment (EDIT_OWN_COMMENTS); delete follows
  the comment's rule: DELETE_OWN_COMMENTS for the author, DELETE_ALL_COMMENTS for holders. Nobody else sets
  one.
- **Projects:** project administrators (ADMINISTER_PROJECTS, including the lead and server administrators)
  may set and delete; anyone who can see the project may read. Values steer programs, so visibility is not
  permission to change them. This settles the brief's question.
- **People:** only the person themselves and server administrators may set or delete; `visible_users`
  includes project mates, so writes don't follow it. Without `accountId` it is the caller;
  `userKey`/`username` are ignored.
- **Boards and sprints:** boards need project administrators; sprints need MANAGE_SPRINTS_PERMISSION.
- **Issue types:** whoever can see the type may read its properties; only server administrators set or
  delete them.

### Operations

All 28 operations in the brief are built, and the four for issue type properties that the A5 brief hands
to this item; nothing is left out, and `api/overlay.json` stays as it is. What
doesn't fit is refused or done another way, with a row in `docs/compat/decisions.md`.

- Issues: `/rest/api/3/issue/{issueIdOrKey}/properties` and `/{propertyKey}`.
- Comments: `/rest/api/3/comment/{commentId}/properties` and `/{propertyKey}`.
- Projects: `/rest/api/3/project/{projectIdOrKey}/properties` and `/{propertyKey}`.
- People: `/rest/api/3/user/properties` and `/{propertyKey}`, with `accountId`.
- Issue types: `/rest/api/3/issuetype/{issueTypeId}/properties` and `/{propertyKey}
  (`getIssueTypePropertyKeys`, `deleteIssueTypeProperty`, `getIssueTypeProperty`, `setIssueTypeProperty`).
- Boards: `/rest/agile/1.0/board/{boardId}/properties` and `/{propertyKey}`.
- Sprints: `/rest/agile/1.0/sprint/{sprintId}/properties` and `/{propertyKey}` (`getPropertiesKeys`,
  `deleteProperty`, `getProperty`, `setProperty`).
- Bulk issues: `POST /rest/api/3/issue/properties` (`bulkSetIssuesPropertiesList`), `POST
  /rest/api/3/issue/properties/multi` (`bulkSetIssuePropertiesByIssue`), `DELETE`/`PUT` on
  `.../properties/{propertyKey}`.

**Answers.** Keys: `{"keys":[{"key","self"}]}`, sorted, empty when none. Getting one: `{"key","value"}`;
missing key or thing: 404. Setting: 201 new, 200 replaced with the property; deleting: 204; missing: 404.

**Bulk operations** run in one transaction and answer 303 with a finished task, as deleting a field does (no
task service). Hidden, missing or archived issue IDs are ignored. An issue that is named twice gets both. A bulk request must name its issues, a value to
match or `hasProperty`; an empty filter would change every visible issue, so it gives 400. `bulkSetIssueProperty` takes a
constant `value` only; `expression` gives 400 (Jira expressions don't exist here, H5).

## What changes

- Migration `0072_properties.sql` with the seven tables.
- New package `internal/properties` with the limits, checks, visibility per kind and handlers.
- Routes in `internal/server/server.go`; one issue property's GET shares the `{part}` route with comments,
  as a literal route collides with the issue create-metadata routes.
- The 32 operation IDs in `api/operations.json` under A15; regenerate `api/openapi.json`,
  `internal/api/types.gen.go` and `web/src/api/schema.d.ts`; mock handlers in `web/mock` and an example for
  each operation in `web/mock/server.test.ts`.
- Rows in `docs/compat/decisions.md`: issue writes by Edit issues (and skipped in bulk), comment writes by comment grants, user
  properties by `accountId`, bulk operations synchronous with a required filter and no expressions, limits,
  and no history, notification, webhook or `updated` change.
- No web page and no change to the web app.

## Tests

- Each operation: normal, missing thing, missing key, bad key or value, over the limits, not signed in,
  visible but not allowed, and hidden things answering like missing ones.
- Issue types: read by whoever sees the type, changed only by server administrators; deleting a type
  removes its properties.
- Issue properties: a viewer without Edit issues reads but gets 403 on set and delete; the bulk
  operations skip such an issue like a hidden one.
- Visibility for each kind: an issue hidden by its security level; a limited comment for its author, a role
  or group member, a server administrator and an outsider; a project in the trash; a person seen by
  themselves, an administrator, a project mate and a stranger; a board and a sprint of a hidden project.
- Who may change: any viewer of an issue; a comment's author and a holder of DELETE_ALL_COMMENTS; a project
  administrator and a member; a person and an administrator; a board administrator; a sprint manager.
- Limits: key 255 and 256 characters, value 32768 and 32769 bytes, 100 and 101 keys, the bulk list limits,
  an empty filter, `expression`, a contradictory `currentValue` with `hasProperty` false.
- Delete cascade and bulk: deleting an issue, a comment, a sprint and a project for good, trash and restore;
  each bulk operation, hidden and missing IDs ignored, `currentValue` and `hasProperty` filters, all or
  none, the finished task, and no `updated`, history, notification or webhook change.
- The upgrade of an existing database.

## Left for later

- Finding issues by property values.
- Properties of work logs (A9) and dashboards (R4); they would add a table later.
- `getIssue`'s `properties` parameter stays ignored; that field already carries computed flags.
- Jira expressions (H5), a real task endpoint, and properties in the Jira import.
