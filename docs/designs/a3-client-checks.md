# A3: Checks with real API clients

Issue: [#22](https://github.com/occupysaas/gidora/issues/22)

## Decisions

**What must pass for 0.1.0:** configuring jira-cli, showing the current user,
listing projects and boards, and listing, filtering, viewing, creating, editing,
labelling, assigning, commenting on, moving and deleting issues.
[Clients](../compat/clients.md) lists the rest.

**The unmodified release** of jira-cli runs at a fixed version, checked against
a checksum. We learn what it needs from its documentation and its requests, not
from its code.

**One script, `compat/jira-cli.sh`,** needs only the address of a running Gidora
and an administrator. It makes its own project and API token and removes them.
jira-cli gets an empty home directory. Each change is checked through Gidora's
API, because a client can report success for something that didn't happen.

**What can't work yet is checked too.** Such a check must fail with a known
message. When it passes or fails differently, the script fails, so whoever adds
the feature turns it into a normal check.

**A small part of version 2.** jira-cli uses `/rest/api/2/` even for cloud sites
and can't be configured without it. Gidora answers only the operations it needs,
in `internal/server/version2.go`, by passing them to version 3. Two of them,
the plain project list and `issue/createmeta`, are deprecated in version 3. So
none are in the contract, which has no deprecated operations.

## Left for later

- Turning wiki markup into rich text.
- Comments inside `getIssue`, and `startOfDay()` and similar functions in JQL.
- Other clients, once the maintainer approves them.
