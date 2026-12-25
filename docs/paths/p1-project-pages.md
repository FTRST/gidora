# P1: Project list and settings

Issue: [#18](https://github.com/occupysaas/gidora/issues/18)

- **Track:** P, Projects and people
- **Size:** Medium
- **Needs:** [C5](c5-app-shell.md), [C3](c3-database-signin-projects.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A project list, a create dialog and a settings page for name, key, lead and description.

## Out of scope

- Workflow and field settings.

## Code areas

- `web/src/projects`
- `internal/projects`

## Decisions needed

- What happens to issue keys when a project key changes.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p1-project-pages.md`.
3. Work on a branch named `p1-project-pages`. The pull request says `Closes #18`.
