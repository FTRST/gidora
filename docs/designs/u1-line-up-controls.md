# U1: Line up fields, lists and buttons

Issue [#290](https://github.com/occupysaas/gidora/issues/290) · [Plan](../superpowers/plans/2026-12-27-line-up-controls.md)

## Why

A button can appear beside a label or a hint instead of beside its input.
A translated label can take two lines. Controls sharing a line should have
the same top and height, with at least 44 pixels to tap.

## Decisions

Keep C5's FormRow, FormField and FormActions. Subgrid already gives each
visual row its own label, control and message tracks. Aligning bottoms would
count errors. Fixed label heights would cut off long names. No script needs
to measure the page. Keep the 14rem columns and let actions wrap within one
column. Give the editor a compact row for its short style list and icon strip.

A line of buttons alone needs no label or message tracks. Let flex wrap
whole buttons and stretch peers on each line. Keep InlineEdit's actions
below the editor, which can hold several fields or a long text. Check the
clickable labels of checkboxes and radio buttons, since the marks inside
are intentionally smaller. Keep separate lists, cards and columns independent.

## What changes

I checked all 208 Vue templates under web/src. These are the places with
neighbouring controls, grouped by what determines their height.

| Place | Finding and change |
| --- | --- |
| FormRow, FormField, FormActions | Messages and labels already share tracks. Keep long messages inside their column. A two-line action can exceed the input's 44 pixels. Fit two lines and keep wrapped groups at the start. |
| RichTextEditor | The style list has its own wrapper beside a wrapping toolbar. Use the compact FormRow. Keep the link and picture rows on the usual grid. |
| App, ChoiceMenu, NotificationBell, DashboardPage | An inline icon in a wrapper can leave room for a text baseline below it. Give the wrapper a flex layout so the menu and bell sit level with bare buttons. |
| Results | Sort buttons in separate table cells can have different heights. Fill the shared header height. The issue checkbox stands beside a link. Each card is independent. |
| Schemes in workflows, IssueChildren | Edit and delete, or show more and add, can share a text baseline. Give each pair a wrapping flex line. |
| ScreenTabs | A long tab can force horizontal scrolling. Wrap tabs and long names. |
| AppDialog, PageHeader, InlineEdit | Footer actions, discard actions, page actions and Save and Cancel already wrap as whole buttons. The heading pencil stands alone. Keep these layouts. |

The rest of the audit found the following rows already using the shared
grid or wrapping groups. Names are component file names without the suffix.
All dialog footer slots use AppDialog.

- Fields and actions in ApiTokens, EmailSchedule, RuleTrial (IssuePicker),
  BoardPage, BurndownChart, ColumnsPage, FilterReport, SprintDialog,
  StatusReport, VelocityReport, DashboardsPage, IssueTypeSchemes,
  PrioritySchemes, ProjectFields, ScreensPage, IssueDialog, pages/ComponentsPage,
  AuditPage, JiraImport, Provisioning, SignInSettings, SecurityPage, VersionsPage,
  SearchPage (JqlInput), SimpleSearch, NewSecret, ActionEditor and RuleEditor
  (PersonPicker). Dates use the same height as text and selects. The scale
  helper calculates chart ticks only.
- Weekdays in EmailSchedule and RuleDialog, options in ScreensPage and
  GadgetDialog, and IconChoice use equal targets per flex or grid line.
  WebhookDialog and ColumnChooser have independent lists in columns.
  SchemeRecipients and SchemeGrants place a fixed icon beside each name.
  Their list items stretch together on each line.
- Button groups in Consent, Programs, RulePage, BoardCards (column tabs and
  card actions), BoardPage (quick filters), BoardsPage, ColumnsPage,
  QuickFilters, SprintHeader, DashboardView, DashboardsPage, ChoicesPage,
  FieldsPage, IssueTypeSchemes, IssueTypesPage, LinkTypesPage, PrioritiesPage,
  PrioritySchemes, ResolutionsPage, ScreensPage and SettingsPage.
- CommentForm, IssueActivity, IssueComments, IssuePage (including TellPeople),
  Votes, Watchers, WebLinks, Worklogs, NotificationSchemePage, NotificationsPage,
  pages/ComponentsPage, GroupsPage, PeoplePage, Provisioning, RolesPage,
  SchemePage, SchemesPage, SecurityPage, projects/ComponentsPage,
  DeletedProjectsPage, ProjectGroups, ProjectMembers and VersionsPage.
- ColumnChooser, Filters, FiltersPage, Results (bulk actions), SearchPage,
  WebhookPage, ActionEditor, WorkflowDiagram and WorkflowEditor. Other page
  headers have at most one boxed action beside links. Other tables contain
  text or links. An icon beside a name or a file has no control neighbour.

## Tests

Use the same check at the existing accessibility stops, including dialogs.
Compare overlapping pairs within each row, with one pixel for rounding.
Report the controls and both measurements. Exercise errors, hints, a long
label, wrapped actions and deliberate misalignment. A source check catches
direct field siblings in hand-built flex and multi-column grid rows.

## Left for later

Check native date widgets and keyboard focus by hand across browsers.
Playwright here covers Chromium on desktop and phone.
