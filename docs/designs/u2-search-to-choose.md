# U2 Search to choose

[Issue 291](https://github.com/occupysaas/gidora/issues/291) · [Plan](../superpowers/plans/2026-12-26-search-to-choose.md)

## Why

A person knows a name or an issue summary. They shouldn't need an account
ID or have to read hundreds of options to pick one.

## Decisions

- Use search for kinds of lists people can grow beyond 20. Counting today's
  entries would change the control between sites and as a site grows.
- One editable combobox keeps focus in its input. A listbox and active
  descendant let a reader hear the choices. A native datalist accepts
  arbitrary text and can't distinguish names from stored keys.
- Open with suggestions. Wait briefly after typing and ignore superseded
  replies. Keep the chosen label until editing, offer clear for optional
  fields, and refuse a save with unfinished text. Even a whole key needs
  confirmation. Escape dismisses suggestions first. Position them against
  the viewport inside the dialog so scrolling can't clip them.
- Use the existing people, group, project, filter and issue searches.
  Search labels locally when the form already has a constrained list
  such as members, permitted choices or project metadata. Never widen
  a choice to the whole directory. Only the server matches addresses.
  Hidden and absent people both give “Nobody found that you can see”.
- Project members lose the ID fallback. Keep the ID on the account page.
  The log searches the administrators' list of people, which has those who
  left. It also looks up an exact former name in the log itself.
- Typed text that isn't a choice stops a form from being sent. Buttons that
  save without a form ask `unchosen` first. A field outside forms, such as the
  project of a board, goes back to its choice when it loses the focus.
- Keep a drop-down where the list stays small: sprints that aren't closed,
  columns of a board, tabs of a screen, sign-in providers.
- Tell people has one field for people and groups instead of a search
  field above a list.

## What changes

Each row covers the drop-downs in the named Vue files under web/src.
Menus, rich text mentions and JQL completion keep their own navigation.

| Files | Search | Keep short or fixed |
|---|---|---|
| account/EmailSchedule, NotificationSettings, ProjectNotifications | project | frequency, times, zone, delivery |
| automation/MessageEditor, RuleDialog, RuleTrial | recipient, issue | event, time, zone |
| boards/BoardCards, BoardPage, ColumnsPage, EstimatesPage, SprintDialog | project, board, estimate field | status, position, sprint, column |
| boards/BurndownChart, FilterReport, StatusReport, VelocityReport | | count, period, interval, status |
| dashboards/DashboardsPage, GadgetDialog, ReportSettings | filter, field, board, sprint | view, gadget, sizes, period, interval, status, count |
| fields/FieldsPage, IssueTypeSchemes, IssueTypesPage, PrioritiesPage, PrioritySchemes | project | kind, type, level, priority |
| fields/ProjectFields, ResolutionsPage, ScreensPage, SettingsPage | project, resolution, screens including overrides, default choice | type, scope, tab |
| issues/CommentReaders, CustomControl, TellPeople | audience including groups, custom options, versions, components, people and recipients | |
| issues/IssueChildren, IssueDialog, IssuePage, SprintField, Worklogs | project, assignee, reporter, security, resolution | type, priority, status, sprint, estimate adjustment |
| issues/IssueLinks, IssuePicker, ParentPicker, IssueParent | relation, issue, parent | |
| notifications/NotificationSchemePage, NotificationSchemesPage, ProjectNotificationScheme | group, person, field, scheme | recipient kind, role |
| pages/ComponentsPage, richtext/RichTextEditor, webhooks/SecretChoice | | sample status and delivery, style, secret mode |
| people/AuditPage, GroupPage, PeoplePage, RolesPage, SignInSettings | actor, person, group | category, account level, role, provider, source |
| permissions/AccessReasons, PersonPicker, LevelMapping, ProjectPermissions, ProjectSecurity, SchemePage, SchemesPage, SecurityPage | person, group, field, level, scheme | holder kind, role |
| projects/ComponentsPage, ProjectGroups, ProjectMembers, ProjectPage, ProjectTypes, VersionsPage | component, lead, group, member, scheme, version | assignment rule, role, version state |
| search/BulkDialog, GiveDialog, ShareDialog, SimpleSearch | field, person, project, group, assignee | action, move, mode, share kind, role, type, status, attachment state |
| workflows/ActionEditor, MoveDialog, ProjectWorkflow, Replacements, RuleEditor | field, person, screen, workflow, group | action, priority, status, operation, rule kind, role, permission |
| workflows/Schemes, StatusDialog, WorkflowList | scheme, workflow, copy source | status, category |

## Tests

Check reversed replies, retry, unfinished text, keyboard selection,
Escape in a dialog, translated labels, alignment and accessibility at 320px.

## Left for later

The log has no search for part of a former name. Some forms still load the
whole list, because they check defaults or what depends on a choice.
