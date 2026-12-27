# R5 Dashboards in the app

[Issue 202](https://github.com/occupysaas/gidora/issues/202) · [Plan](../superpowers/plans/2026-12-27-dashboard-pages.md)

## Why

[R4](r4-dashboards.md) keeps dashboards in the server, but nobody can see one.
The home page is almost empty too, though everyone starts there.

## Decisions

**Pages.** `/dashboards` lists all that the reader can see, and can show only their
own, starred ones or those shared with them. `/dashboards/{id}` shows one. The choice of
a list and the name to look for are in the address, as for filters.

**Home page.** Each person can choose a dashboard. The server keeps that choice
under `/rest/gidora/1/dashboard/{id}/home`, so it is there on every device. Like
a star it survives loss of access and doesn't count meanwhile. It goes away with the
dashboard. Settings of a person would also have held it, but then every reader would have
to check access.

**What the home page shows without a dashboard.** My open issues, the issues that
changed last in the reader's projects, and links to some projects and to the dashboards.
Nothing is saved for this. Creating a dashboard for each person would fill the database
with copies that nobody chose and that later versions couldn't improve. Someone without a
project reads what to do next instead.

**Changing.** Only the owner sees the controls. Everyone else can star and copy.
Sharing and giving away use the dialogs of [filters](a13-shared-filters.md).

**Arranging.** The menu of a gadget moves it up, down, or to the column before or
after. This works the same with a mouse, a finger, a keyboard and a screen reader. The focus stays
on the menu, and the new place is announced. A narrow window shows one column, in
the order of the columns. There, up and down pass from one column into the next, and
the moves between columns are left out because nothing would seem to happen. Dragging is left
out: with columns of different heights, scrolling and touch it would need more
code than all other moves together.

**Gadgets.** Four can be added: results of a filter, my open issues, issues by field, and
text. My open issues and issues by field are new modules. Text is plain, because
a rich text would need checks of the document on reading, and settings are free JSON.
Reports come with R6. One that the API added shows its title and that
it can't be shown yet. The color that the API can set isn't shown.

**Settings.** One property named `config` holds them. The API accepts any JSON there, so the
app reads each value on its own and falls back to a usual one. Numbers are
kept within limits.

**Rights.** A gadget asks with the rights of whoever looks. If its filter is hidden or gone, it says
so without a name, as the server gives the same answer for both.

**Counting.** `POST /rest/gidora/1/issue-counts` counts in the database, for a
filter, a JQL query or all visible issues. Counting in the browser would need every issue.
It reuses the query of the search and its time limit. It returns the most
frequent values, up to 50, how many issues have another value and how many have none. An issue with
two labels counts for both, so the numbers can add up to more than the total. Each value comes with
the JQL that finds its issues. Components and versions also carry the key of their project,
as two projects can use the same name. Fields need a list of values: dates, numbers and texts are refused.

**Loading.** At most three gadgets load at a time, first those in view. Each one
fails and is retried on its own. Nothing refreshes by itself. A button loads all again.

**Hidden projects in shares.** A dashboard can be shared with a project that its owner
no longer sees. The published operations replace all shares, so renaming would have
ended that one or failed. An entry of the type `project-unknown` that comes back with
its ID now stays.

**Locks.** Choosing a home page locks the dashboard first, then the row of the person.

## What changes

- `home_dashboards`, three operations for the home page and one for counts.
- `web/src/dashboards`, the home page, and an entry in the main menu.
- `ShareDialog` and `GiveDialog` also work for dashboards. `ChoiceMenu` can hold actions.

## Tests

- Server: the choice and its loss, counts for each field against the search, limits,
  hidden filters and projects, custom fields, bad input, hidden shares.
- App: moves in one and in several columns, settings of every shape, the queue.
- Browser: create, add, move, share, copy and delete, home page, hidden filter, reader
  without rights, retry, width and accessibility in three languages.

## Left for later

Reports on dashboards (R6), rich text, dragging, colors and automatic refresh.
