# A16: Pictures and categories for projects

Issue: [#224](https://github.com/occupysaas/gidora/issues/224), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Give a project a picture, own or from a fixed set, and people too.
- Group projects by category in the list.
- The documented checks for keys and names, and the list of recent projects.

## Out of scope

- Templates for projects.

## Code areas

- `internal/projects`, `internal/attachments`
- `web/src/projects`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getAllSystemAvatars`, `createIssueTypeAvatar`, `getRecent`, `getAllProjectTypes`, `getAllAccessibleProjectTypes`, `getProjectTypeByKey`, `getAccessibleProjectTypeByKey`, `updateProjectAvatar`, `deleteProjectAvatar`, `createProjectAvatar`, `getAllProjectAvatars`, `getAllProjectCategories`, `createProjectCategory`, `removeProjectCategory`, `getProjectCategoryById`, `updateProjectCategory`, `validateProjectKey`, `getValidProjectKey`, `getValidProjectName`, `getAvatars`, `storeAvatar`, `deleteAvatar`, `getAvatarImageByType`, `getAvatarImageByID`, `getAvatarImageByOwner`

## Decisions needed

- How uploaded pictures are made safe. W5 has code for that.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a16-project-details.md`.
3. Work on a branch named `a16-project-details`. The pull request says `Closes #224`.
