# R5: Arrange dashboards in the app

Issue: [#202](https://github.com/occupysaas/gidora/issues/202), part of [#37](https://github.com/occupysaas/gidora/issues/37)

- **Track:** R, Reports and dashboards
- **Size:** Large
- **Needs:** [R4](r4-dashboards.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Create, name, copy, share and delete a dashboard, and choose one as the home page.
- Add, move and remove gadgets, also by keyboard and on a phone.
- First gadgets: the results of a filter, my open issues, and the number of issues for each value of a field.

## Out of scope

- Gadgets with reports (R6).

## Code areas

- `web/src/dashboards`, new

## Decisions needed

- What the home page shows to someone without a dashboard.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/r5-dashboard-pages.md`.
3. Work on a branch named `r5-dashboard-pages`. The pull request says `Closes #202`.
