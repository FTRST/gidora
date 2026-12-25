# A3: Checks with real API clients

Issue: [#22](https://github.com/occupysaas/gidora/issues/22)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** [C4](c4-issue-core.md)
- **Notes:** independent

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Run the unmodified, MIT-licensed `jira-cli` against Gidora in GitHub Actions.
- A page that lists what works, what differs and what is missing.
- A bug report for each difference.

## Out of scope

- Paid clients.
- Automated runs against a live Jira account.

## Code areas

- `compat/`
- `docs/compat/`

## Decisions needed

- Which commands must pass for 0.1.0.
- Which other openly licensed clients to propose to the maintainer.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a3-client-checks.md`.
3. Work on a branch named `a3-client-checks`. The pull request says `Closes #22`.
