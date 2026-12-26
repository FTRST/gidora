# J1: Read a Jira site and report

Issue: [#126](https://github.com/occupysaas/gidora/issues/126), part of [#39](https://github.com/occupysaas/gidora/issues/39)

- **Track:** J, Jira import
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A client that reads projects, people, statuses, fields, issues, comments and history from Jira Cloud through its documented API, with paging, rate limits and retries.
- `gidora import-jira -check`, which writes nothing to the database and lists what will come over, what will change and what won't come over.
- A file with the people it found, where an administrator can fill in missing addresses.
- A made-up Jira for tests, which the other items also use.

## Out of scope

- Writing anything to Gidora.
- Jira Data Center.

## Code areas

- `internal/jira`
- `cmd/gidora`

## Decisions needed

The [design for the whole area](../designs/jira-import.md) settles the rest.

- How to read a large site without keeping it all in memory.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/j1-jira-check.md`.
3. Work on a branch named `j1-jira-check`. The pull request says `Closes #126`.
