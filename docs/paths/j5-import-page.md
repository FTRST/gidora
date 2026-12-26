# J5: Page to run an import

Issue: [#130](https://github.com/occupysaas/gidora/issues/130), part of [#39](https://github.com/occupysaas/gidora/issues/39)

- **Track:** J, Jira import
- **Size:** Large
- **Needs:** [J2](j2-import-issues.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Server administrators can check a Jira site, choose projects, match people, start the import and follow its progress in the web app.
- The import continues when the page closes. After a server restart it pauses until an administrator enters the Jira token again to resume.

## Out of scope

- Scheduled imports.

## Code areas

- `internal/jira`, `internal/server`
- `web/src`

## Decisions needed

The [design for the whole area](../designs/jira-import.md) settles the rest.

- Where the token is kept while an import runs, and when it is deleted.
- How to keep the server from being used to reach private addresses.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/j5-import-page.md`.
3. Work on a branch named `j5-import-page`. The pull request says `Closes #130`.
