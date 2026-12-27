# P13 Speed with large projects

[Issue 145](https://github.com/occupysaas/gidora/issues/145) · [Plan](../superpowers/plans/2026-12-26-large-projects.md)

## Why

Nobody had tried Gidora with a really large project. With 100,000 issues some searches
gave up after five seconds, and a board hid every card after the first thousand.

## Decisions

**Good enough** means, on a usual runner of GitHub Actions and for one person at a time:

| What | Median | Slowest |
| --- | --- | --- |
| Opening an issue, a page of a list, a board or a search | 300 ms | 1 s |
| A search with a watcher or with text | 1 s | 2 s |
| Changing an issue | 300 ms | 1 s |
| Giving another status to a fifth of the issues | 10 s | 10 s |

**Measure first.** `go run ./scripts/large fill` puts made-up content into an empty database
with SQL, the same each time: 100,000 issues in one project, 20,000 in one with sprints,
30 small projects, security levels on 95 % of the issues of the two large ones, watchers,
comments, 27 custom fields, and members through groups and roles. `measure` asks a running
server through its API as an administrator, a usual member and someone who sees one issue in
twenty. A Go command and not a test, so that everyone can use it with their own computer.

**A workflow of its own runs it**, only by hand. It reports the times and fails only if an
answer is wrong. Times on shared runners are not steady, and a check that fails for no
reason gets ignored. On a computer of your own, `measure -limits` also fails if a time is
more than twice its limit.

**Only change what was too slow.** Each change below has its numbers. What was fast enough
stayed as it is, such as the backlog, the page of an issue and saving.

**Who watches an issue is decided once for all issues.** For each issue the search asked
which of its watchers can see it. Now it looks up who can see each project and each
security level once. That needs the rule of `VisibleIssue` a second time, for many people
instead of one: `SeesIssue`, next to it, with the view `level_people` for what `open_levels` says about
one person. A test compares both rules for every person and issue. The other choice, storing who sees what
in a table, would need an update with every change of a group, role or scheme, and one
forgotten update would show private issues.

**Words come from the index.** The index has the first 128 characters of each word. To rule out
longer words the search also split the whole text of each candidate. A query of
up to 40 characters can't contain such a word, so it doesn't need that.
A search in the summary or the description first asks the index of both together.

**PostgreSQL learns what splitting a text costs.** It thought that this is as cheap as comparing two
numbers and read whole tables instead of the index. The migration sets the cost of
these functions. Two more things keep it on the index: it doesn't learn how frequent
the word is, and in a custom field it can't use the index of the field instead. Without them, a
frequent word took 2.9 instead of 0.3 seconds, and any word in a short custom text one to three.

**Each search gets a plan for its own values.** After five runs PostgreSQL uses one plan of a prepared
statement for all values. For a word in the description that is in nearly every issue this took
2.2 seconds instead of 0.1. So the search itself isn't a prepared statement any more.

**No `NULLS LAST` for fields that always have a value.** The order is the same, but only
without it can PostgreSQL read the newest issues from the index.

**Queries aren't compiled.** PostgreSQL compiles a query that it finds expensive (`jit`).
For these searches that took longer than running them. Gidora turns it off
for its own connections. `?jit=on` in the address of the database keeps it.

**Sprints and names** are looked up once and not for each issue.

**No new index, no long lock.** The migration only defines a view and the cost of three functions. It took
less than 0.1 seconds with this content, so an upgrade needs no pause.

**A large board has pages in each column.** Up to 1,000 issues nothing changes: all cards come
at once. With more, each column starts with 100 cards and has a "Show more" button. The
headings count all issues. The other choices were:

- One list for the whole board with more on demand. A column whose cards rank low
  would stay empty for hundreds of clicks.
- Only a limit and a filter. Then nobody can move a card between two that the filter hides.
- Drawing only the cards in view. The browser's own search, the keyboard and screen readers
  would miss the rest.

**An operation of our own**, `getColumnIssues`, returns such a page. The published one has no
filter by status except `jql`, which the board doesn't support.

**The order stays right next to cards that aren't loaded**, because a move names its
neighbour and the server ranks it there. Below the last loaded card is above the
next one. That isn't the bottom of the column, so the dialog offers "Bottom" only when the
column is loaded to its end.

## Numbers

Median and slowest of five requests in milliseconds, on a desktop computer with other work
going on, and PostgreSQL limited to four processors and 4 GB. In each cell: the administrator · the usual
member · the person who sees little. "–" means that at least one search gave up after five seconds. Both versions had a fresh copy of the same database. The computer was busier during "Before", so small
differences mean nothing. In a calmer round, the old version needed 202 · 183 · 70 for everything, and the
searches with "–" for a watcher or a frequent word gave up as well.

| Request | Before | After |
| --- | --- | --- |
| A page of the board | 106 / 203 · 95 / 124 · 64 / 118 | 80 / 123 · 76 / 85 · 51 / 77 |
| A page of the backlog | 82 / 129 · 85 / 124 · 62 / 151 | 87 / 107 · 88 / 89 · 52 / 85 |
| Search: everything, newest first | 292 / 330 · 248 / 295 · 104 / 131 | 74 / 93 · 67 / 70 · 32 / 48 |
| `assignee = "Person 7"` | 62 / 108 · 2512 / 3323 · 2484 / 2695 | 55 / 83 · 175 / 238 · 76 / 81 |
| The same in a custom field | 75 / 145 · 2657 / 3743 · 2415 / 3906 | 85 / 111 · 229 / 291 · 107 / 122 |
| `resolution IS EMPTY ORDER BY priority` | 1519 / 1689 · 243 / 584 · 160 / 261 | 313 / 374 · 256 / 274 · 77 / 89 |
| `sprint IN openSprints()` | 320 / 863 · 346 / 446 · 400 / 576 | 46 / 60 · 42 / 46 · 59 / 93 |
| A closed sprint | 1008 / 1328 · 900 / 974 · 386 / 469 | 85 / 131 · 99 / 109 · 66 / 73 |
| `watcher = currentUser()` | – · – · – | 32 / 48 · 267 / 286 · 171 / 197 |
| `watcher = "Person 7"` | – · – · – | 281 / 302 · 373 / 403 · 174 / 186 |
| `watcher IS EMPTY` | – · – · – | 337 / 362 · 345 / 474 · 446 / 649 |
| `watcher != currentUser()` | – · – · – | 815 / 916 · 892 / 1095 · 873 / 1191 |
| `watcher IN membersOf(…)` | – | 783 / 957 |
| `text ~` a word in nearly every issue | – · – · 796 / 915 | 400 / 474 · 360 / 524 · 138 / 199 |
| `text ~` a word in every second issue, by change | 1193 / 3664 · – · 113 / 141 | 294 / 546 · 175 / 191 · 72 / 108 |
| `summary ~` a rare word | 592 / 620 · 592 / 614 · 65 / 68 | 135 / 246 · 168 / 177 · 19 / 24 |
| `description ~` a rare word | 1223 / 1259 · 957 / 992 · 103 / 106 | 278 / 320 · 345 / 464 · 98 / 118 |
| A frequent word in a long custom text | 1375 / 2167 · 1343 / 1559 · 1397 / 1674 | 779 / 1072 · 428 / 517 · 190 / 200 |
| A frequent word in a short custom text | 1920 / 2446 · 2369 / 2506 · 1635 / 2305 | 326 / 358 · 270 / 305 · 128 / 132 |

Opening an issue takes 5 to 7 ms, and any change of one 21 ms, 49 at most. A page of a column of the
large board takes 71 to 96 ms. These were fast before too.

Giving another status to over 20,000 issues took 6.3 and 7.5 seconds before and 6.9 in the last round. Its code
is the same, and it depends on the computer more than anything else: in other rounds it took 11 to 20
seconds, once 54, and once in each version the measurement gave up after a minute. So this limit isn't safe.
Opening an issue meanwhile took 9 ms, 62 at most. Deleting the status then took 44 ms.

In the last round all but two were within the limits: the search by resolution had 313 ms, and the first
request for the columns of a board, with nothing in memory yet, took 1.2 seconds. In busier
rounds more were over, and that first request took up to 3.2 seconds, and 4.5 in the old version. More than
two would fail the check. The database was a new copy each time, unlike in the workflow, which fills it just before.
Since then, fields can be limited to projects and types
([F8](f8-field-contexts.md)), which adds a check to searches in custom fields. Those numbers don't include it.
No runner of GitHub Actions has measured this yet. If its times differ, the limits stay and the margin may change.

Tried and left out, because they didn't help or did harm:

| Try | Result |
| --- | --- |
| `plan_cache_mode = force_custom_plan` for a search | Many searches two to five times slower, 516 instead of 103 ms for all issues. It also applies inside functions, which were then planned for each issue. |
| Statistics about the words in custom fields | No difference |
| `open_levels` on top of the new view | Each change of an issue 10 to 20 ms slower |

## What changes

- `scripts/large` and `.github/workflows/large.yml`.
- `internal/search`: watchers, sprints, words, people and the order.
- `SeesIssue` in `internal/access`, and the view `level_people`.
- `getColumnIssues` in `internal/boards`, and the board in `web/src/boards`.

## Tests

- `SeesIssue` and `VisibleIssue` agree for every person and issue: levels with each kind of
  holder, a new lead, another role, someone who left, someone inactive, and the trash.
- What each operator finds for watchers and for words, also in custom fields, with `NOT` and `EMPTY`.
- Pages of a column: privacy, bad input, the order, the backlog and sprints.
- The browser: more cards by keyboard, the focus, the counts, a move next to cards that
  aren't loaded, a failed page, statuses without a column, and the usual checks of width and
  accessibility.
- Not in the tests: both versions gave the same answers to 947 of 1,020 requests, 702 of them
  searches, asked as three people with a smaller copy of this content. For the other 73 the
  old version gave up, so there was nothing to compare.

## Left for later

- Many people at once.
- A board can't be filtered, and has no "Bottom" for a column that isn't loaded to its end.
- Without the permission to change the order, a card that moved to another column of a large
  board shows at the start or the end of what is loaded. Its rank is right, and so is
  its place after a reload.
- The backlog's "Bottom" is still below the last loaded issue, as before.
