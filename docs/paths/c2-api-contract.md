# C2: API contract and mock data

Issue: [#2](https://github.com/occupysaas/gidora/issues/2)

- **Track:** C, Core
- **Size:** Large
- **Needs:** [C1](c1-skeleton-ci.md)
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The part of the REST API v3 description that 0.1.0 needs, with the source of each operation.
- The board and backlog operations from the Jira Software API description.
- Generated TypeScript types and Go request and response types.
- A mock server with made-up data, so UI work can start before the server is ready.
- Notices for any description that is reused, after checking its licence.

## Out of scope

- Working endpoints.

## Code areas

- `api/`
- `web/src/api`
- `internal/api`
- `NOTICE`

## Decisions needed

- Which operations are in 0.1.0.
- Which generators to use.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/c2-api-contract.md`.
3. Work on a branch named `c2-api-contract`. The pull request says `Closes #2`.
