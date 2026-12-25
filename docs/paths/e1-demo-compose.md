# E1: Demo data and Docker Compose

Issue: [#28](https://github.com/occupysaas/gidora/issues/28)

- **Track:** E, Release
- **Size:** Medium
- **Needs:** [C4](c4-issue-core.md), [C5](c5-app-shell.md)
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- `docker compose up` starts Gidora and PostgreSQL.
- Made-up demo projects, people and issues in several languages, and a way to reset them.

## Out of scope

- A hosted demo.

## Code areas

- `Dockerfile`, `compose.yaml`
- `internal/demo`

## Decisions needed

- Whether demo data loads by default.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/e1-demo-compose.md`.
3. Work on a branch named `e1-demo-compose`. The pull request says `Closes #28`.
