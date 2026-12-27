# A18. A workflow for each issue type

## Why

A bug can need review even when tasks go straight to done. Projects can share
those choices and still use one board.

## Decisions

- Keep a scheme per distinct old workflow, using the already unique workflow
  name. New projects start on the built-in scheme. A simple assignment reuses
  an automatic scheme. An administrator's edit makes it permanent. An unused
  automatic scheme must not prevent deletion of its workflow.
- Keep projects.workflow_id as a derived default for old readers and the audit
  trigger. Derive it at the project write boundary. Store overrides once per
  scheme, with foreign keys to prevent dangling types or workflows. Resolve
  by project and type without storing a copy on each issue.
- S10 stores unfinished graphs. It cannot stage assignments or changes across
  projects. Refuse draft requests and edits of active schemes through legacy
  operations. Use a versioned, synchronous update with explicit replacements.
  A bulk issue job can partly succeed, so it cannot publish a scheme.
- Take 712403 first, then the existing catalog locks in project order. Lock
  affected issues in ID order before writing history and settling resolutions.
  Use one transaction even when projects share the scheme. Include restricted
  issues for administrators. Repair trashed projects when restored.
- When changing type keep a valid status. Otherwise offer a choice in the app.
  Without a choice prefer the first status in the same category, then the
  initial move. Use the normal issue write path for all families.

## What changes

The workflow_id readers are workflows/service (assignment, deletion and
catalog), workflows/status (replacement), metadata/status (board and type
lists), issues/transitions (locks and moves), issues/rank (category locks),
access/access (groups in conditions), jira/project and jira/workflow (import
ownership), server/trash_test (import fixture) and scripts/large/seed.sql (assignment). The administration trigger
records the default. Drafts, workflow status rows and import checkpoints have
their own workflow IDs. Boards take the union. Moves use just one workflow.

The current board schema has one project per board. S12 adds several boards
per project. It does not add a board spanning projects. Keep this scope.
Imports also own one workflow. Stop a resume if mappings changed.
The built-in scheme stays simple so new projects always have a safe default.
Block a scheme update while a project using it is in the trash. Workflow
graph changes can still require status repair on restore.

## Tests

Exercise permissions, hidden projects, missing targets, stale versions,
history, type changes, per-type moves and keyboard assignment.

## Left for later

Scheme drafts and background publication.
