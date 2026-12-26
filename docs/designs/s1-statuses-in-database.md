# S1: Statuses in the database

Issue: [#68](https://github.com/occupysaas/gidora/issues/68)

The maintainer agreed to both decisions on 26 December 2026. The steps are in the
[plan](../superpowers/plans/2026-12-26-statuses-in-database.md).

## Why

The three statuses are fixed in the code, and other code relies on their IDs:
"1 may enter the backlog", "3 is resolved". Workflows (S2) need statuses that
administrators add. This item moves them to the database and makes the code ask
for a status's category instead of its ID.

**Done means:** nobody notices, except that a fourth status added straight to the
database works everywhere.

**Not here:** ways to add or change statuses (S2, S3), choosing the allowed moves
(S2), and choosing columns (S4).

## Decision 1: who owns a status

| | Whole server | Each project |
|---|---|---|
| Sharing a workflow between projects | Works as it is | Needs copies of its statuses |
| `status = Review` in a search over several projects | One status | Many with the same name |
| Existing IDs 1, 2 and 3 | Stay | New ones for each project, which breaks API clients and saved filters |
| Who can change them (S2) | Server administrators only | Project administrators too |
| Who can see the names | Everyone who is signed in | Members of the project |

**The whole server.** Each project will still choose which statuses it
uses, through its workflow. The cost is that a name such as "Legal hold" is
visible to every signed-in person. S3 should say so where a status is added.

Names are unique, ignoring case, because searches and API clients use them.

## Decision 2: names in other languages

| | |
|---|---|
| **Translate the built-in names, show others as written** | As now. A team writes "In Prüfung" once and everyone sees that. |
| Let administrators enter a name for each language | More to fill in, and most would stay empty. The API has one name per status, so clients couldn't show the others. Can be added later. |

A status is translated when its name is exactly To Do, In Progress or Done.
Renaming one to "Shipped" shows "Shipped" to everyone.

One thing needs fixing. The page translates any built-in name wherever it
appears, so a status called "High" or "Member" would be translated as a priority
or a role. The translation will be told what kind of name it has.

## Storage

One table, `statuses`: ID, name, description, category and position in lists.

- The first three keep the IDs 1, 2 and 3. New ones start at 10000.
- The category is a PostgreSQL enum in the order `new`, `indeterminate`, `done`.
  These are the keys that API clients know, and the enum sorts as searches do now.
- `issues.status_id` refers to the table, so a status in use can't be deleted.
- No existing issue row changes.

**The backlog rule moves to the server.** The database now insists that a backlog
issue has status 1. Such a check can't look in another table, so it goes. The
server checks the category when an issue enters the backlog, and already returns
an issue to the board when its status changes. If both happen at once, the
existing transactions make one of them start again. S2 must decide what happens
to backlog issues when a status changes category.

**No cache.** Issues get their status in the query that reads them, and lists read
the small table. A cache would go stale when there is more than one server.

## What changes

| Place | Now | After |
|---|---|---|
| New issues | status 1 | the first status in the To Do category, until S2 lets a workflow choose |
| Backlog | status 1 | any status in the To Do category |
| Resolution "Done" | status 3 | any status in the Done category |
| Search by category or resolution | compares status IDs | compares categories |
| Board and allowed moves | the fixed list | the table, by position: one column and one move for each status |
| History | names from the code | names from the table. Old entries keep the name they had |
| Category list in the API | categories in use | always the three |
| Demo | finds statuses by name | the first status in the wanted category, so renaming doesn't break it |
| Backlog page | one list for status 1 | one list for whatever the server returns |
| Board on a wide screen | three columns wide | as many as there are, scrolling sideways when they don't fit |
| Move dialog | offers the backlog for status 1 | asks for the category, which a card must keep after a move |
| Mock server | has categories, checks status 1 | checks the category |

Sorting by status stays by ID, as documented in `docs/compat/decisions.md`. Rows
there about statuses are updated.

## Approaches

1. **A table that everything reads.** One place to look, and S2 only
   adds operations. It touches most packages, once.
2. **Keep the three in the code and add a table for extra ones.** A smaller change
   now, but every query and list has to combine two sources for good.
3. **Copy the category onto each issue.** Quicker category searches, and the
   database could keep the backlog rule. Changing a status's category would have
   to rewrite all its issues. Worth another look only if searches prove slow.

## Tests

- **Nothing changed:** the existing Go, browser and jira-cli tests pass. Only tests
  that name something this design moves may be edited.
- **A fourth and fifth status work:** a test adds "Ready" (To Do) and "Rejected"
  (Done) to the database, then checks the board, backlog, moves, resolution,
  history, and search by status, category and resolution, with paging.
- **At once:** an issue enters the backlog while its status changes. It never ends
  up in the backlog with another category.
- **Upgrade:** a database from 0.1.0 with issues on the board and in the backlog
  keeps every status and place.
- **Browser:** with the extra statuses, the board works at phone width, the
  backlog shows "Ready" issues, and a status called "High" isn't translated.

## Steps

One pull request, in commits that each build:

1. The table, and the package that reads it.
2. Issues, history, moves and backlog.
3. Search, boards, project statuses and demo.
4. The web app and the mock server.
5. Documents.

## Left for later

For S2, which lets people change statuses:

- What happens to backlog issues when their status changes category.
- Always keeping a status in the To Do category, because new issues need one.
- Limits on names. A name that is only a number is confusing, because a search
  takes it as an ID first. The search page sends names, so it has this problem too.
- The create dialog shows a general message when no status is left for new issues.
- The backlog could show the status of each card, now that it can hold several.
- An index on `issues.status_id`, if deleting a status is slow.

For S4: which statuses share a column.
