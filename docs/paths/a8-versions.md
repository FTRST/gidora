# A8: Versions and releases

Issue: [#217](https://github.com/occupysaas/gidora/issues/217), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Project administrators define versions with dates, put them in order, and release or archive them.
- Issues have versions that they affect and that fix them, also in JQL.
- A page with the progress of each version.
- Releasing a version asks what to do with unfinished issues.

## Out of scope

- Reports about versions.

## Code areas

- `internal/projects`, `internal/issues`, `internal/search`
- `web/src/projects`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getProjectVersionsPaginated`, `getProjectVersions`, `createVersion`, `getVersion`, `updateVersion`, `mergeVersions`, `moveVersion`, `getVersionRelatedIssues`, `getRelatedWork`, `createRelatedWork`, `updateRelatedWork`, `deleteAndReplaceVersion`, `getVersionUnresolvedIssues`, `deleteRelatedWork`, `getAllVersions`

## Decisions needed

- Whether the page counts issues that someone can't see.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a8-versions.md`.
3. Work on a branch named `a8-versions`. The pull request says `Closes #217`.
