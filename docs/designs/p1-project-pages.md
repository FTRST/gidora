# P1: Project list and settings

Issue: [#18](https://github.com/occupysaas/gidora/issues/18)

## Decisions

**A project's former keys keep working,** as
[documented for Jira](https://confluence.atlassian.com/adminjiraserver/editing-a-project-key-938847080.html).
When DEMO becomes SHOP, `DEMO-1` still finds the issue, whose key is now
`SHOP-1`, and the web app moves the address to the new key. No other project can
take DEMO, but the project itself can go back to it. Moving the project to the
trash frees all its keys. The database function `project_with_key` is the one
place that knows this. Every lookup by project key must use it.

**The list** shows the projects that the person can see, by name. The search text
is in the address.

**The settings page** is the project's page for now: `/projects/SHOP`. It uses
the same editing in place as an issue. Members can read it, and administrators
can change it.

**Creating** asks only for a name and a key, and suggests the key. Whoever creates
the project leads it.

## Left for later

- Adding people to a project from the web app: P2. Until then only the API can,
  so the list of possible leads has only those members.
- Deleting a project from the web app. The API can.
- `project = DEMO` in searches has to accept former keys too: Q1.
