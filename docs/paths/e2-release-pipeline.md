# E2: Release pipeline

Issue: [#29](https://github.com/occupysaas/gidora/issues/29)

- **Track:** E, Release
- **Size:** Medium
- **Needs:** [E1](e1-demo-compose.md)
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Binaries and a container image built in GitHub Actions from a tag, with checksums.
- Dependency notices included in each release.

## Out of scope

- Package managers.

## Code areas

- `.github/workflows/`
- `RELEASING.md`

## Decisions needed

- Which platforms to build for.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/e2-release-pipeline.md`.
3. Work on a branch named `e2-release-pipeline`. The pull request says `Closes #29`.
