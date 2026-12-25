# C1: App skeleton and CI

Issue: [#1](https://github.com/occupysaas/gidora/issues/1)

- **Track:** C, Core
- **Size:** Large
- **Needs:** nothing
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A Go server that starts, answers a health check and serves the embedded web app.
- A Vue, TypeScript, Pinia, Tailwind 4 and vue-i18n app with one page.
- A short trial of TypeScript 7.1 with `@vue/content-mapper` for checking `.vue` files. If it fails, use `typescript-native-bridge` with `vue-tsc`.
- GitHub Actions for Go, web and browser tests. Every job has `timeout-minutes: 15` and runs only for what changed.
- CI checks for sign-off, missing translations and dependency licences.

## Out of scope

- Any product feature.
- Release packaging (E2).

## Code areas

- `cmd/gidora`, `internal/server`
- `web/`
- `.github/workflows/`

## Decisions needed

- Which TypeScript setup the trial supports.
- How CI chooses the affected jobs.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/c1-skeleton-ci.md`.
3. Work on a branch named `c1-skeleton-ci`. The pull request says `Closes #1`.
