# Import of parents, links, work logs and votes: plan

Spec: [design](../../designs/j7-import-links.md)

1. **Fake site** (`jiratest/site.go`): SHOP-1 gets a link to SHOP-3 and one to DEMO-1, work logs in
   two pages, voters and web links. SHOP-3 is a sub-task of SHOP-1. DEMO has the other ends.
2. **Read** (`read.go`, `client.go`): typed parent, links, work logs, estimates; `Worklogs` pages like
   `Comments`; votes, worklog and remotelink are allowed paths.
3. **Types** (`report.go`): `kind(Issue)` by name and level. Test: a table of names and levels.
4. **Save with the page** (`page.go`, `worklogs.go`): estimates and work logs.
5. **Save per issue** (`watchers.go`, `weblinks.go`): votes and web links with a saved state.
6. **Last step** (`relations.go`): parents, then sub-tasks without one, then links.
7. **Report**: codes, five languages, footer. **Docs**: guide, known gaps, decisions, changelog.
8. Try it with the two trial projects and compare every issue with Jira.

**Review focus**
- A sub-task whose parent Jira shows but doesn't list, because of a security level.
- The same link on both ends, and a kind whose two descriptions are the same.
- Work logs added in Jira while pages are read.
- An import that stopped with the version before this one, and continues with this one.
- A global ID that appears twice on an issue.
