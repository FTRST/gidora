# Roadmap

This page splits the work into items that several people can build at once. Each
item has a one-page brief here and an issue labeled `path`.

**Status:** [0.1.0](https://github.com/occupysaas/gidora/releases/tag/v0.1.0) is
out, as an early preview for feedback on the interface. The items under
[After 0.1.0](#after-010) are done and come with 0.2.0. Those under [Next](#next)
are open.

## Next

### Jira import

Track J is the [Jira import](https://github.com/occupysaas/gidora/issues/39), and has
[one design](../designs/jira-import.md) for all of it. Only the "Needs" column
decides the order: an item can be claimed when everything it needs has merged. GitHub
shows the same on each issue as "Blocked by".

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [J1 Read a Jira site and report](j1-jira-check.md) | Large | nothing |  | [#126](https://github.com/occupysaas/gidora/issues/126) |
| [J2 Import projects and issues](j2-import-issues.md) | Large | J1 |  | [#127](https://github.com/occupysaas/gidora/issues/127) |
| [J3 Import custom fields and sprints](j3-import-fields-sprints.md) | Medium | J2 |  | [#128](https://github.com/occupysaas/gidora/issues/128) |
| [J4 Import files and watchers](j4-import-files-watchers.md) | Medium | J2 |  | [#129](https://github.com/occupysaas/gidora/issues/129) |
| [J5 Page to run an import](j5-import-page.md) | Large | J2 |  | [#130](https://github.com/occupysaas/gidora/issues/130) |
| [J6 Try it with a real Jira, and a guide](j6-import-check-guide.md) | Small | J3, J4 | maintainer-only | [#131](https://github.com/occupysaas/gidora/issues/131) |

### Improvements to finished areas

What the areas under [After 0.1.0](#after-010) left open. The same rules apply: only
"Needs" decides the order.

| Item | Size | Needs | Issue |
|---|---|---|---|
| [S6 Rename workflows, and safe saves](s6-workflow-names.md) | Small | nothing | [#133](https://github.com/occupysaas/gidora/issues/133) |
| [S7 More rules for who can make a move](s7-more-move-rules.md) | Medium | nothing | [#134](https://github.com/occupysaas/gidora/issues/134) |
| [S8 Comment and resolution during a move](s8-comments-on-moves.md) | Medium | nothing | [#135](https://github.com/occupysaas/gidora/issues/135) |
| [S9 Actions after a move](s9-actions-after-moves.md) | Medium | nothing | [#136](https://github.com/occupysaas/gidora/issues/136) |
| [S10 Workflow diagram and drafts](s10-workflow-diagram.md) | Large | S6 | [#137](https://github.com/occupysaas/gidora/issues/137) |
| [S11 Limits for board columns](s11-column-limits.md) | Small | nothing | [#138](https://github.com/occupysaas/gidora/issues/138) |
| [S12 Several boards for a project](s12-several-boards.md) | Large | S11 | [#139](https://github.com/occupysaas/gidora/issues/139) |
| [P8 Restore projects from the trash](p8-restore-projects.md) | Medium | nothing | [#140](https://github.com/occupysaas/gidora/issues/140) |
| [P9 More choices for permission schemes](p9-scheme-choices.md) | Small | nothing | [#141](https://github.com/occupysaas/gidora/issues/141) |
| [P10 Move your own cards on the board](p10-move-own-cards.md) | Small | nothing | [#142](https://github.com/occupysaas/gidora/issues/142) |
| [P11 Comments for a role or group only](p11-private-comments.md) | Large | nothing | [#143](https://github.com/occupysaas/gidora/issues/143) |
| [P12 Search by group with membersOf()](p12-members-in-search.md) | Small | nothing | [#144](https://github.com/occupysaas/gidora/issues/144) |
| [P13 Speed with large projects](p13-large-projects.md) | Medium | nothing | [#145](https://github.com/occupysaas/gidora/issues/145) |
| [F7 Fields with a date and a time](f7-date-time-fields.md) | Medium | nothing | [#146](https://github.com/occupysaas/gidora/issues/146) |
| [F8 Different choices for each project](f8-field-contexts.md) | Large | nothing | [#147](https://github.com/occupysaas/gidora/issues/147) |
| [F9 Choose the columns of search results](f9-search-columns.md) | Medium | nothing | [#148](https://github.com/occupysaas/gidora/issues/148) |
| [F10 Suggestions while typing JQL](f10-jql-suggestions.md) | Medium | nothing | [#149](https://github.com/occupysaas/gidora/issues/149) |
| [N7 Daily summary, quiet hours and settings for a project](n7-quiet-notifications.md) | Large | nothing | [#150](https://github.com/occupysaas/gidora/issues/150) |
| [N8 More for email](n8-email-choices.md) | Medium | nothing | [#151](https://github.com/occupysaas/gidora/issues/151) |
| [N9 Notifications while the app is open, and on devices](n9-live-notifications.md) | Medium | nothing | [#152](https://github.com/occupysaas/gidora/issues/152) |
| [N10 Mention groups, and mentions in custom fields](n10-more-mentions.md) | Medium | nothing | [#153](https://github.com/occupysaas/gidora/issues/153) |
| [L6 Several sign-in providers](l6-several-providers.md) | Medium | nothing | [#154](https://github.com/occupysaas/gidora/issues/154) |
| [L7 Create and deactivate accounts from the provider](l7-deactivate-from-provider.md) | Large | nothing | [#155](https://github.com/occupysaas/gidora/issues/155) |
| [L8 Groups and signing out with more providers](l8-provider-groups-signout.md) | Medium | nothing | [#156](https://github.com/occupysaas/gidora/issues/156) |
| [W5 Thumbnails, and pictures inside texts](w5-pictures.md) | Large | nothing | [#157](https://github.com/occupysaas/gidora/issues/157) |
| [W6 Files while creating an issue](w6-files-on-create.md) | Small | nothing | [#158](https://github.com/occupysaas/gidora/issues/158) |
| [W7 Search for issues with files](w7-search-files.md) | Small | nothing | [#159](https://github.com/occupysaas/gidora/issues/159) |
| [W8 Limits and storage for files](w8-file-storage.md) | Large | nothing | [#160](https://github.com/occupysaas/gidora/issues/160) |
| [B5 Manage sprints in the web app](b5-manage-sprints.md) | Medium | nothing | [#161](https://github.com/occupysaas/gidora/issues/161) |
| [B6 Choose the sprint on an issue](b6-sprint-field.md) | Small | nothing | [#162](https://github.com/occupysaas/gidora/issues/162) |
| [B7 Estimates](b7-estimates.md) | Medium | nothing | [#163](https://github.com/occupysaas/gidora/issues/163) |

## After 0.1.0

These five areas are finished:
[workflows](https://github.com/occupysaas/gidora/issues/33) (S),
[permissions](https://github.com/occupysaas/gidora/issues/34) (P),
[custom fields and screens](https://github.com/occupysaas/gidora/issues/35) (F),
[notifications](https://github.com/occupysaas/gidora/issues/36) (N) and
[single sign-on](https://github.com/occupysaas/gidora/issues/42) (L). So are
[attachments](w4-attachments.md) and [sprints](b4-sprints.md).

| Item | Size | Needs | Issue |
|---|---|---|---|
| [S1 Statuses in the database](s1-statuses-in-database.md) | Medium | nothing | [#68](https://github.com/occupysaas/gidora/issues/68) |
| [S2 Workflows and transitions in the server](s2-workflows.md) | Large | S1 | [#69](https://github.com/occupysaas/gidora/issues/69) |
| [S3 Workflow editor](s3-workflow-editor.md) | Large | S2 | [#70](https://github.com/occupysaas/gidora/issues/70) |
| [S4 Board columns](s4-board-columns.md) | Medium | S2 | [#71](https://github.com/occupysaas/gidora/issues/71) |
| [S5 Rules for status changes](s5-transition-rules.md) | Medium | S2, P4 | [#74](https://github.com/occupysaas/gidora/issues/74) |
| [P3 Named permissions in the server](p3-named-permissions.md) | Medium | nothing | [#72](https://github.com/occupysaas/gidora/issues/72) |
| [P4 Roles that administrators define](p4-custom-roles.md) | Medium | P3 | [#73](https://github.com/occupysaas/gidora/issues/73) |
| [P5 Groups that administrators manage](p5-groups.md) | Medium | P3 | [#75](https://github.com/occupysaas/gidora/issues/75) |
| [P6 Permission schemes](p6-permission-schemes.md) | Large | P4, P5 | [#76](https://github.com/occupysaas/gidora/issues/76) |
| [P7 Security levels for issues](p7-issue-security.md) | Large | P6 | [#77](https://github.com/occupysaas/gidora/issues/77) |
| [F1 Custom fields in the server](f1-custom-fields.md) | Large | nothing | [#78](https://github.com/occupysaas/gidora/issues/78) |
| [F2 Page to manage custom fields](f2-manage-fields.md) | Medium | F1 | [#79](https://github.com/occupysaas/gidora/issues/79) |
| [F3 Custom fields on issues](f3-fields-on-issues.md) | Medium | F1 | [#80](https://github.com/occupysaas/gidora/issues/80) |
| [F4 Search by custom fields](f4-search-custom-fields.md) | Medium | F1 | [#81](https://github.com/occupysaas/gidora/issues/81) |
| [F5 Screens](f5-screens.md) | Large | F3 | [#82](https://github.com/occupysaas/gidora/issues/82) |
| [F6 Fields during a status change](f6-fields-on-transitions.md) | Medium | F5, S2 | [#83](https://github.com/occupysaas/gidora/issues/83) |
| [N1 Watching issues](n1-watching.md) | Medium | nothing | [#84](https://github.com/occupysaas/gidora/issues/84) |
| [N2 Notifications in the server](n2-notification-events.md) | Large | N1 | [#85](https://github.com/occupysaas/gidora/issues/85) |
| [N3 Notifications in the app](n3-notification-list.md) | Medium | N2 | [#86](https://github.com/occupysaas/gidora/issues/86) |
| [N4 Mentions](n4-mentions.md) | Medium | N2 | [#87](https://github.com/occupysaas/gidora/issues/87) |
| [N5 Email](n5-email.md) | Large | N2 | [#88](https://github.com/occupysaas/gidora/issues/88) |
| [N6 Settings for notifications](n6-notification-settings.md) | Small | N3, N5 | [#89](https://github.com/occupysaas/gidora/issues/89) |
| [L1 Sign in with OpenID Connect in the server](l1-openid-sign-in.md) | Medium | nothing | [#90](https://github.com/occupysaas/gidora/issues/90) |
| [L2 Sign-in button and linked accounts](l2-openid-pages.md) | Small | L1 | [#91](https://github.com/occupysaas/gidora/issues/91) |
| [L3 Check with zeroauthy, and a setup guide](l3-openid-provider-check.md) | Medium | L2 | [#92](https://github.com/occupysaas/gidora/issues/92) |
| [L4 New accounts and required single sign-on](l4-openid-accounts.md) | Medium | L2 | [#93](https://github.com/occupysaas/gidora/issues/93) |
| [L5 Groups from the identity provider](l5-openid-groups.md) | Medium | L4, P5 | [#94](https://github.com/occupysaas/gidora/issues/94) |

## Tracks for 0.1.0

Items under "In order" are done one at a time, left to right. Independent items
can be claimed whenever the items they need have merged.

| Track | In order | Independent | Area |
|---|---|---|---|
| C: Core | C1 → C2 → C3 → C4 | C5 | server skeleton, API contract, app shell, CI |
| W: Issues | W1 → W2 → W3 | W4 | issue pages, forms and comments |
| B: Boards | B1 → B2 → B3 → B4 | none | board, backlog and sprints |
| Q: Search | Q1 → Q2 → Q3 → Q4 | none | JQL, search API, filters |
| P: Projects and people | P1 → P2 | none | project settings, users and roles |
| A: REST API | none | A1, A2, A3 | API endpoints and client checks |
| I: Languages and accessibility | none | I1, I2, I3, I4, I5 | message catalogs, accessibility |
| E: Release | E1 → E2 → E3 | none | packaging, release tooling, first-run docs |

## Items for 0.1.0

| Item | Size | Needs | Notes | Issue |
|---|---|---|---|---|
| [C1 App skeleton and CI](c1-skeleton-ci.md) | Large | nothing | maintainer-only | [#1](https://github.com/occupysaas/gidora/issues/1) |
| [C2 API contract and mock data](c2-api-contract.md) | Large | C1 | maintainer-only | [#2](https://github.com/occupysaas/gidora/issues/2) |
| [C3 Database, sign-in and projects](c3-database-signin-projects.md) | Large | C2 | maintainer-only | [#3](https://github.com/occupysaas/gidora/issues/3) |
| [C4 Issue create, read and edit](c4-issue-core.md) | Large | C3 | maintainer-only | [#4](https://github.com/occupysaas/gidora/issues/4) |
| [C5 App shell and shared form components](c5-app-shell.md) | Large | C2 | maintainer-only, independent | [#5](https://github.com/occupysaas/gidora/issues/5) |
| [W1 Issue page](w1-issue-page.md) | Medium | C5 | open | [#6](https://github.com/occupysaas/gidora/issues/6) |
| [W2 Create and edit forms](w2-issue-forms.md) | Medium | W1, C4 | open | [#7](https://github.com/occupysaas/gidora/issues/7) |
| [W3 Comments and activity](w3-comments-activity.md) | Medium | W2 | open | [#8](https://github.com/occupysaas/gidora/issues/8) |
| [W4 Attachments](w4-attachments.md) | Medium | W1, C4 | independent, after 0.1.0 | [#9](https://github.com/occupysaas/gidora/issues/9) |
| [B1 Board](b1-board.md) | Medium | C4, C5 | open | [#10](https://github.com/occupysaas/gidora/issues/10) |
| [B2 Drag and drop with status changes](b2-drag-drop.md) | Medium | B1 | open | [#11](https://github.com/occupysaas/gidora/issues/11) |
| [B3 Backlog](b3-backlog.md) | Medium | B2 | open | [#12](https://github.com/occupysaas/gidora/issues/12) |
| [B4 Sprints](b4-sprints.md) | Large | B3 | after 0.1.0 | [#13](https://github.com/occupysaas/gidora/issues/13) |
| [Q1 JQL parser](q1-jql-parser.md) | Medium | C4 | open | [#14](https://github.com/occupysaas/gidora/issues/14) |
| [Q2 Search API](q2-search-api.md) | Medium | Q1 | open | [#15](https://github.com/occupysaas/gidora/issues/15) |
| [Q3 Search page](q3-search-page.md) | Medium | Q2, C5 | open | [#16](https://github.com/occupysaas/gidora/issues/16) |
| [Q4 Saved filters](q4-saved-filters.md) | Small | Q3 | open | [#17](https://github.com/occupysaas/gidora/issues/17) |
| [P1 Project list and settings](p1-project-pages.md) | Medium | C5, C3 | open | [#18](https://github.com/occupysaas/gidora/issues/18) |
| [P2 Users and roles](p2-users-roles.md) | Medium | P1, A2 | open | [#21](https://github.com/occupysaas/gidora/issues/21) |
| [A1 Fields, priorities and statuses API](a1-metadata-api.md) | Medium | C4 | independent | [#19](https://github.com/occupysaas/gidora/issues/19) |
| [A2 Users and groups API](a2-users-groups-api.md) | Medium | C4 | independent | [#20](https://github.com/occupysaas/gidora/issues/20) |
| [A3 Checks with real API clients](a3-client-checks.md) | Medium | C4 | independent | [#22](https://github.com/occupysaas/gidora/issues/22) |
| [I1 German translation review](i1-german-review.md) | Small | C5 | independent | [#23](https://github.com/occupysaas/gidora/issues/23) |
| [I2 French translation review](i2-french-review.md) | Small | C5 | independent | [#24](https://github.com/occupysaas/gidora/issues/24) |
| [I3 Brazilian Portuguese translation review](i3-brazilian-portuguese-review.md) | Small | C5 | independent | [#25](https://github.com/occupysaas/gidora/issues/25) |
| [I4 Hebrew translation review](i4-hebrew-review.md) | Small | C5 | independent | [#26](https://github.com/occupysaas/gidora/issues/26) |
| [I5 Keyboard and screen-reader pass](i5-accessibility-pass.md) | Medium | C5 | independent | [#27](https://github.com/occupysaas/gidora/issues/27) |
| [E1 Demo data and Docker Compose](e1-demo-compose.md) | Medium | C4, C5 | maintainer-only | [#28](https://github.com/occupysaas/gidora/issues/28) |
| [E2 Release pipeline](e2-release-pipeline.md) | Medium | E1 | maintainer-only | [#29](https://github.com/occupysaas/gidora/issues/29) |
| [E3 First-run docs and 0.1.0](e3-first-release.md) | Medium | E2, W3, B3, Q4, P2, A1, A3, I1, I2, I3, I4, I5 | maintainer-only | [#30](https://github.com/occupysaas/gidora/issues/30) |

The live status is always the issue list:
`gh issue list -R occupysaas/gidora --label path --limit 100`.

## Later

These areas have no briefs yet and can't be claimed. Add a 👍 to an issue to vote
for it. Votes and 0.1.0 feedback help set the order. The security review is
needed for 1.0.0 whatever the votes say.

- [Reports and dashboards](https://github.com/occupysaas/gidora/issues/37)
- [Automation](https://github.com/occupysaas/gidora/issues/38)
- [Webhooks and app support](https://github.com/occupysaas/gidora/issues/40)
- [Remaining REST API operations](https://github.com/occupysaas/gidora/issues/41)
- [Security review for 1.0.0](https://github.com/occupysaas/gidora/issues/43)

## Claiming

- **Claim:** comment `claiming` on the issue. The maintainer confirms by adding
  `claimed` and assigning you.
- **First comment wins.** A `claiming` comment holds the item, and its track if
  the item is in order, until the maintainer confirms or declines it.
- **Release:** comment `released` if you stop. The maintainer then removes
  `claimed`. When a claim goes quiet, the maintainer asks before releasing it.
- **The latest word counts.** `released`, or `declined` from the maintainer,
  cancels the claims before it.
- **Finish:** the pull request says `Closes #<issue>`.

## Free items

An item is free when all of these hold:

- its issue is open, with no `claimed` label and no waiting `claiming` comment
- every item it needs has merged
- no other in-order item in its track is claimed or waiting (independent items
  and those under [Next](#next) ignore this rule and don't count toward it)
- it isn't `maintainer-only`, unless you are the maintainer

## Database migrations

A new migration takes its number when its branch merges: the next one after the
latest on `main`. Don't reserve numbers.
