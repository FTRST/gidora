# A10: Priorities that administrators define

Issue: [#219](https://github.com/occupysaas/gidora/issues/219), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Create, rename, order and delete priorities, and choose the usual one.
- Choose which priorities a project offers, with the documented schemes.
- Deleting one asks what its issues get instead.

## Out of scope

- Priorities computed from other fields.

## Code areas

- `internal/metadata`, `internal/projects`
- `web/src/fields`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`createPriority`, `setDefaultPriority`, `movePriorities`, `deletePriority`, `getPriority`, `updatePriority`, `getPrioritySchemes`, `createPriorityScheme`, `suggestedPrioritiesForMappings`, `getAvailablePrioritiesByPriorityScheme`, `deletePriorityScheme`, `updatePriorityScheme`, `getPrioritiesByPriorityScheme`, `getProjectsByPriorityScheme`

## Decisions needed

- How a priority looks without relying on color.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a10-priorities.md`.
3. Work on a branch named `a10-priorities`. The pull request says `Closes #219`.
