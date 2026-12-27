# A7: Components

Issue: [#216](https://github.com/occupysaas/gidora/issues/216), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Project administrators define components with a lead. An issue can have several.
- On forms, on issues, in search and in JQL.
- A component's lead can become the assignee of new issues.

## Out of scope

- Components over several projects.

## Code areas

- `internal/projects`, `internal/issues`, `internal/search`
- `web/src/projects`, `web/src/issues`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`findComponentsForProjects`, `createComponent`, `deleteComponent`, `getComponent`, `updateComponent`, `getComponentRelatedIssues`, `getProjectComponentsPaginated`, `getProjectComponents`

## Decisions needed

- What a new issue with several components does about the assignee.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a7-components.md`.
3. Work on a branch named `a7-components`. The pull request says `Closes #216`.
