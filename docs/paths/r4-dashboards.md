# R4: Dashboards in the server

Issue: [#201](https://github.com/occupysaas/gidora/issues/201), part of [#37](https://github.com/occupysaas/gidora/issues/37)

- **Track:** R, Reports and dashboards
- **Size:** Large
- **Needs:** [A13](a13-shared-filters.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The documented operations for dashboards and what is on them.
- Private at first. Sharing follows the same rules as shared filters.
- Someone who opens a shared dashboard sees only what they could see anyway.

## Out of scope

- Pages for dashboards (R5).
- Gadgets from other makers.

## Code areas

- `internal/dashboards`, new
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`getAllDashboards`, `createDashboard`, `bulkEditDashboards`, `getAllAvailableDashboardGadgets`, `getDashboardsPaginated`, `getAllGadgets`, `addGadget`, `removeGadget`, `updateGadget`, `getDashboardItemPropertyKeys`, `deleteDashboardItemProperty`, `getDashboardItemProperty`, `setDashboardItemProperty`, `deleteDashboard`, `getDashboard`, `updateDashboard`, `copyDashboard`

## Decisions needed

- How our own gadgets are named in documented operations that expect others.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/r4-dashboards.md`.
3. Work on a branch named `r4-dashboards`. The pull request says `Closes #201`.
