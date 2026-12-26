# Fields during a status change

[Design](../../designs/f6-fields-on-transitions.md)

- [x] In internal/server/transition_screens_test.go, web/mock/server.test.ts
  and web/e2e/transition-screens.spec.ts check 404, field errors, rollback,
  history, workflow round trips and cancelling and saving on the board.
- [x] In internal/workflows/{graph,service}.go validate transitionScreen
  and lock the catalogue. In internal/fields/screens.go read by ID and
  reject deletion with 409 and workflow names.
- [x] In internal/issues/{transitions,issues,screens,fields}.go expand
  ordered fields and pass fields and update through change and checkScreen.
  Mirror this in web/mock/{data,handlers,screens,workflows}.ts.
- [x] In web/src/workflows/{graph.ts,catalog.ts,WorkflowsPage.vue,WorkflowEditor.vue,MoveDialog.vue}
  load and save the selected screen. In web/src/fields/ScreensPage.vue show blocking workflow names.
  In web/src/issues/{IssuePage.vue,IssueDialog.vue,TransitionDialog.vue,choices.ts,useIssue.ts}
  share the dialog with web/src/boards/{moves.ts,BoardCards.vue}. Check all
  five web/src/locales/*.json files and run the permitted builds and checks.

## Review Focus

- Missing and null rules, unknown IDs and deletion during a save.
- Required zero, blank documents, hidden fields and users without edit rights.
- A refused save followed by a retry, queued moves and a failed rank.
- Focus after closing, 320px width and Hebrew direction.
