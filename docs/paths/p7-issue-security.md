# P7: Security levels for issues

Issue: [#77](https://github.com/occupysaas/gidora/issues/77), part of [#34](https://github.com/occupysaas/gidora/issues/34)

- **Track:** P, Projects and people
- **Size:** Large
- **Needs:** [P6](p6-permission-schemes.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Levels that limit who can see an issue inside a project.
- A hidden issue appears nowhere: not in search, counts, boards, the backlog, history, labels, people lists or notifications. Tests cover each.
- Someone who can't see an issue gets the same answer as for one that doesn't exist.

## Out of scope

- Hiding single comments or fields.

## Code areas

- `internal/access`, and every query that uses `visible_projects`
- `web/src/issues`
- migrations

## Decisions needed

- How the check stays fast with many issues.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/p7-issue-security.md`, and get the maintainer's
   agreement before building.
3. Work on a branch named `p7-issue-security`. The pull request says `Closes #77`.
