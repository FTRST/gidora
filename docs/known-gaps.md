# Known gaps

What the 0.1.0 preview doesn't do yet. If something here matters to you, add a
👍 to its issue, or open one. Missing from this list? That is worth
[reporting](https://github.com/occupysaas/gidora/issues/new?template=interface-feedback.yml).

**Don't use it for sensitive data or expose it to the internet.** There has been
no [security review](https://github.com/occupysaas/gidora/issues/43), and
nothing limits repeated sign-in attempts.

## In the web app

- [Single sign-on](single-sign-on.md) supports one provider. Roles and groups don't
  come from it, and it doesn't deactivate accounts. An older invitation
  may show the removal button before a password was set. Ask an administrator
  for a password link first.
- No [attachments](https://github.com/occupysaas/gidora/issues/9) or
  [sprints](https://github.com/occupysaas/gidora/issues/13).
- [Notifications](designs/n3-notification-list.md) cover assignments, status
  changes and new comments. Preferences, mentions and email come later.
- [Roles](designs/p4-custom-roles.md) have the same permissions across projects.
  Each member has one role per project. Groups cannot hold roles yet.
- [Notifications](designs/n2-notification-events.md) are available through the API.
  The [list in the app](https://github.com/occupysaas/gidora/issues/86), preferences,
  mentions and email come later.
- Administrators can manage other people's watches only through the API.
- There are no emails. An administrator passes on the links for new accounts and forgotten passwords.
- The [workflow editor](designs/s3-workflow-editor.md) cannot rename workflows.
  It saves shared status edits separately after the graph. Each status has its
  own board column.
- Three fixed roles: Administrator, Member and Viewer.
  Clients can check [named permissions](designs/p3-named-permissions.md).
  [Choosing what each role grants](https://github.com/occupysaas/gidora/issues/34) comes later.
- Workflows are configured through the API. The [editor](https://github.com/occupysaas/gidora/issues/33)
  comes later. Each status has its own board column.
- [Custom fields](https://github.com/occupysaas/gidora/issues/35) can be managed
  and filled in through the API only. They apply everywhere and JQL cannot
  search them yet.
- No sub-tasks or links between issues.
- No [reports or dashboards](https://github.com/occupysaas/gidora/issues/37).
  The home page is almost empty.
- The board shows at most 1,000 issues and has no filters. Changes by other
  people appear after reloading.
- The text editor has no tables or mentions. Text that contains something it
  can't edit is shown but can't be changed in the web app.
- Saved filters are private. There are no suggestions while typing JQL.
- Projects can be deleted through the API only.
- Dates in searches count in UTC.

## Accessibility

Every page was checked with a keyboard, at high zoom and with an automatic
checker, but **nobody has tried a screen reader yet**. The
[accessibility design](designs/i5-accessibility-pass.md) lists what to try.

- On a phone or at high zoom, Tab goes through an issue's comments before some
  of its details.
- Required fields aren't marked until you leave one empty.
- On narrow screens, search results can only be sorted with JQL.

## Languages

German, French, Brazilian Portuguese and Hebrew were translated and reviewed by
AI. No native speaker has checked them yet, so corrections are very welcome.
Messages about mistakes in JQL, and some other messages from the server, are only
in English.

## API

- Each project uses one global workflow for all issue types. Changes apply
  immediately. There are no server drafts, conditions, rules or transition screens.

- Gidora has a small part of the Jira Cloud REST API.
  [`api/operations.json`](../api/operations.json) lists the operations, and
  [the decisions](compat/decisions.md) say where they differ.
  [The rest](https://github.com/occupysaas/gidora/issues/41) comes later.
- One client has been tested, [jira-cli](compat/clients.md).
- No [webhooks or apps](https://github.com/occupysaas/gidora/issues/40) or
  [import](https://github.com/occupysaas/gidora/issues/39).

## Running it

- The programs for macOS and Windows aren't signed, so these systems warn about
  them. They are built automatically, but nobody has tried them yet.
- Upgrading from one preview to the next should work, but isn't promised. Make a
  copy of the database first.
