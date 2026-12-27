# A26: Commits, builds and deployments on issues

Issue: [#235](https://github.com/occupysaas/gidora/issues/235), part of [#41](https://github.com/occupysaas/gidora/issues/41)

- **Track:** A, REST API
- **Size:** Large
- **Needs:** [H3](h3-oauth-apps.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Another program can tell Gidora about branches, commits, pull requests, builds and deployments that name an issue, through the documented operations.
- The issue shows them with links. Someone who can't see the issue learns nothing.
- A guide for one free tool.

## Out of scope

- Reading code repositories.
- Feature flags, incidents and security findings.

## Code areas

- `internal/devinfo`, new
- `web/src/issues`
- migrations

## Operations

From the public API descriptions, by operation ID. If one doesn't fit Gidora, leave it
out and say why in `docs/compat/decisions.md`.

`storeDevelopmentInformation`, `getRepository`, `deleteRepository`, `deleteByProperties`, `existsByProperties`, `deleteEntity`, `submitDeployments`, `deleteDeploymentsByProperty`, `getDeploymentByKey`, `deleteDeploymentByKey`, `getDeploymentGatingStatusByKey`, `submitBuilds`, `deleteBuildsByProperty`, `getBuildByKey`, `deleteBuildByKey`

## Decisions needed

- Which programs may send this, since these operations are made for apps.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a26-development-info.md`.
3. Work on a branch named `a26-development-info`. The pull request says `Closes #235`.
