# P8: Restore projects from the trash

Issue: [#140](https://github.com/occupysaas/gidora/issues/140), left open by [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Server administrators can see deleted projects, restore them, and delete them for good.
- A restored project fits today's workflow, roles, fields and schemes, even if these changed while it was in the trash.
- What happens if another project has its key by now.

## Out of scope

- A trash for single issues.

## Code areas

- `internal/projects`
- `web/src/projects`

## Decisions needed

- How long the trash keeps a project.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p8-restore-projects.md`.
3. Work on a branch named `p8-restore-projects`. The pull request says `Closes #140`.
