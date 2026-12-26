# Plan: actions after a move (S9)

Design: [s9-actions-after-moves.md](../../designs/s9-actions-after-moves.md).
Test suites run only in GitHub Actions.

## Task 1: read and store actions

- `internal/rules/actions.go`: `type Action struct { ID *string; Key string; Parameters map[string]string }`,
  `ParseActions(json.RawMessage) ([]Action, error)`. No database.
- `internal/issues/actions.go`: `CheckAction(field *fields.Field, options []fields.Option, a rules.Action) (message string)`
  checks a value, for the workflow service.
- `internal/workflows/graph.go`: let `actions` through in a move, check people, fields and
  values, lock the named fields after the screens, store the list.
- `internal/fields`: `Named(ctx, tx, keys)` locks fields, also those in the trash. 409 when
  deleting a field or a choice that `ActionsNaming` finds.
- Tests: `internal/rules/actions_test.go`, `TestSaveMoveActions` (400 for each bad input with
  the move's name, round trip, omitted means none), `TestDeleteNamedByAction` (409, trash and
  restore work).

## Task 2: run them

- `moves()` reads the list. `issue.act()` applies it in `change` and `create`, after the checks
  of the dialog and before anything is written. `saveCustom` is split into reading and writing,
  so that dialog and actions give one change per field.
- `issues.PlainDocument(text)`, moved from `internal/server/version2.go`.
- Tests in `internal/server/move_actions_test.go`: values of each kind, append, order, action
  over dialog, stale settings, security levels, one history entry, one notification, creation,
  no permission needed.

## Task 3: mock server

- `web/mock/actions.ts`: the same checks and effects. `workflows.ts`, `handlers.ts` and
  `fields.ts` call it. Tests in `web/mock/actions.test.ts`.

## Task 4: web

- `web/src/workflows/actions.ts`: types, `useActionText`. `ActionEditor.vue`: the section.
  `graph.ts` keeps actions. `catalog.ts` loads fields, choices and people.
- `boards/moves.ts`: reads the card again after every move.
- `web/e2e/move-actions.spec.ts`: by keyboard, on issue and board, and three languages with axe.
- Five locales.

## Task 5: documents

`decisions.md`, `known-gaps.md`, `CHANGELOG.md`.

## Review Focus

- Can an action assign or notify someone who can't see the issue afterwards?
- Does anything read custom fields or write an issue without the visibility filter?
- Can a stale action block a move, or half of its effect be saved?
- Does one field get two history entries when dialog and action both change it?
- Deleting a choice or field while a workflow that names it is being saved.
- Lock order: workflow change lock, project, schemes, groups, roles, screen revision,
  issue or workflow, fields, resolutions.
