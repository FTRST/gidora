# Changelog

## Unreleased

- Preview a Jira Cloud import with `gidora import-jira -check`. Save a private
  CSV of people to fill in addresses Jira hides.
- Limit an issue to people in a security level. Server administrators can share
  schemes across projects and choose a default level for new issues.
- Workflows can ask for fields during a status change. The board, issue page
  and API save the fields and status together.
- Permission schemes decide who can do what in the projects that use them. They can
  allow something to roles, groups, single people, the project lead, the reporter and
  the assignee. Project settings say why someone has a permission.
- Plan work in sprints: create them on the backlog page, fill them, start one and
  complete it. The board then shows the active sprint. Search with `sprint` in JQL.
  Boards without sprints stay as they are.
- Server administrators can choose the order, visibility and requirements of
  issue fields by project and issue type in Account under Screens.
- Attach files to issues. They are stored in the database, and each can have up to
  25 MiB unless `GIDORA_ATTACHMENT_MB` says otherwise. Roles get three new
  permissions, which follow those for comments.
- Choose on your account page which events reach you in the app and by email.
- Groups from the identity provider can fill groups in Gidora and decide who is a
  server administrator, updated at each sign-in. Sessions from the provider then end
  after 12 hours.
- Gidora can send notifications and password links [by email](docs/email.md), in
  each person's language. Every notification email has a link that stops them.
- Workflows can limit who can make a move, by project role or to the assignee and
  reporter. The board, the issue page and the API offer only the moves that are allowed.
- Search custom fields by name or ID in JQL, sort by single values and see
  up to five custom fields in the results.
- Server administrators can manage custom fields and choices from their account
  page and see how many issues use a field before removing it.
- Type `@` in a description or comment to mention someone who can see the issue.
  They get a notification and start watching.
- View and edit custom fields on issues and fill them in when creating an issue.
- Server administrators can manage groups in People. A group can have a role in a
  project, and everyone in it gets that role.
- Project administrators can choose the board’s columns and put several statuses in
  one. The board says when issues have a status without a column.
- Server administrators can edit workflows in Account and switch a project’s
  workflow in its settings. Members can see which workflow their project uses.
- Administrators can let everyone with an address in chosen email domains get an
  account when they first sign in through the provider, and can turn passwords off.
  `gidora allow-passwords` turns them back on.
- A [guide](docs/single-sign-on.md) to single sign-on, checked in CI against zeroauthy.
- Open the bell to see notifications, follow changes and mark them as read or unread.
- Server administrators can define project roles and set a default for new members.
- Sign in with your OpenID Connect provider and manage the link in your account.
  Administrators can remove another person’s link in People.
- The API lists assignments, status changes and new comments for each person
  and lets them mark notifications as read or unread.
- Administrators can define shared workflows through the API. Each project uses
  its workflow for new issues, moves and board columns.
- Administrators can add custom fields through the API. Issues can store text,
  numbers, dates, choices and people, with changes in the issue history.
- Clients can list and check permissions for projects and issues. The three roles keep their existing access.
- Watch issues, see who watches them and find yours with `watcher = currentUser()`.
  You can turn off automatic watching on your account page.
- Statuses are in the database, ready for a workflow editor. Upgrading keeps every
  issue's status.
- The board can have more than three columns.

## 0.1.0

The first preview, made for feedback on the interface. It isn't ready for real
work: see the [known gaps](docs/known-gaps.md) and the
[security policy](SECURITY.md).

- **Projects** with three roles: Administrator, Member and Viewer. A project is
  only visible to its members and to server administrators.
- **Issues** with rich text, comments and a history of changes.
- **A board** with drag and drop, which also works by keyboard and on a phone.
- **A backlog** for each project.
- **Search** with simple controls or JQL, and private saved filters.
- **People:** invitations and password resets by link, without email.
- **Five languages:** English, German, French, Brazilian Portuguese and Hebrew,
  with right-to-left layouts. Light and dark themes.
- **A REST API** that follows part of the Jira Cloud REST API, checked with
  [jira-cli](docs/compat/clients.md).
- **Demo data** and a Docker Compose file to try it out.
