# C2: API contract and mock data

Issue: [#2](https://github.com/occupysaas/gidora/issues/2)

## Decisions

**0.1.0 covers 68 operations**, listed in `api/operations.json` under the
roadmap item that builds each one. The file is the place to argue about scope.

**No deprecated operations.** The older board and backlog issue lists stop
working in Jira on 30 January 2027, so the contract uses their replacements
under `/rest/software/1.0/`. The older search, priority list and similar
operations are left out too. If A3 finds that a client still needs one, decide
there.

**Atlassian's text is left out.** Both descriptions are Apache-2.0, so reuse is
allowed with a notice. Removing descriptions and examples keeps their wording
out of Gidora anyway. Response descriptions are the standard HTTP names.

**The issue fields have a schema of our own** in `api/overlay.json`, because the
published one says only "any object".

**Generators:** `openapi-typescript` for TypeScript, `openapi-fetch` as the
client, and `oapi-codegen` for Go types only. C3 decides how the server routes
requests. `openapi-typescript` needs an older TypeScript, so it has its own
package in `api/`. CI fails if generated files are out of date.

**The mock runs inside Vite** and holds its state in memory. It answers every
operation, and tests check each answer against the contract. It is for building
screens, not a reference for exact Jira behavior: search understands only simple
clauses, and there are no permissions.

## Gaps for later items

- The public API has no operation for deactivating a user. P2 needs one of our
  own.
- Signing in from the web app isn't part of the published API. C3 adds it.
