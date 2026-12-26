# C3: Database, sign-in and projects

Issue: [#3](https://github.com/occupysaas/gidora/issues/3)

## Decisions

**One organization per server.** The maintainer chose this for 0.1.0. Whoever
hosts Gidora for several customers gives each a server and database of its own.

**Projects are separate and private.** People see only the projects they were
added to; administrators see all. Any other project answers exactly like one
that doesn't exist. The rule is the database function `visible_projects`, and
every later query for issues, boards or search must use it.

**Two levels for now.** Administrators create, change and delete projects and
choose their members. Members can see them. P2 adds roles. The project lead is
always a member.

**Accounts are made on the command line** with `gidora add-user`, also the first
administrator. A setup page would let whoever finds a new server first take it
over. P2 adds pages.

**Sessions** are random values in an `HttpOnly`, `SameSite=Lax` cookie and last
30 days. **API tokens** work with the email address through basic
authentication, and can't create or list tokens. The database holds only hashes
of both. **Passwords** use Argon2id. Go's own cross-origin protection stops other
sites from using someone's session.

**Our own operations** live under `/rest/gidora/1/` and are part of the contract:
the session, API tokens and project members.

**The standard library routes requests.** Its patterns cover everything the
contract needs.

**Migrations** are numbered SQL files that run when the server starts, all in one
transaction. A server refuses a database that a newer version has changed.

**Tests use a real PostgreSQL** in CI, with a database for each test.

What differs from the published API is in
[docs/compat/decisions.md](../compat/decisions.md).

## Left for later

- Limiting repeated sign-in attempts. Until then, don't expose Gidora to the
  internet, as SECURITY.md says.
- Changing or resetting a password: P2.
- What happens to issue keys when a project key changes: P1.
- Restoring a deleted project.
