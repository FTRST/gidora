# F10 Suggestions while typing JQL

[Issue 149](https://github.com/occupysaas/gidora/issues/149) · [Plan](../superpowers/plans/2026-12-26-jql-suggestions.md)

## Why

Nobody remembers the exact name of every field, sprint and label. Today a typing
mistake only shows after the search was sent, and the names have to be looked up
somewhere else.

## Decisions

**Use the two published operations.** `GET /jql/autocompletedata` lists fields,
operators, functions and reserved words. `GET /jql/autocompletedata/suggestions`
lists values for one field. The POST form of the first can limit fields to projects
and merge fields of the same name. Gidora's fields belong to all projects and
it can't search merged fields, so that form is left out.

**The browser finds the place in the unfinished query.**

| | |
|---|---|
| The server gets the whole query and the position | One grammar, but a request for every key, and an operation of our own |
| **The browser scans the text** | Fields and operators appear at once. A second, small reading of the grammar |

The scanner only decides what to suggest. It never says that a query is wrong, and
gives up quietly where it doesn't understand the text. The server's parser stays the
only judge.

**The parser is the source of the list.** Field names, operators, sorting, functions and
reserved words come from the tables that the parser itself uses. A test
builds a query from every combination and parses it. Another one does the same for
what the browser would insert.

**Values are what search could already find.** Each kind repeats the condition of the
lookup that resolves the value in a search:

| Values | Who gets them |
|---|---|
| Projects | those who can see the project |
| Issues, labels | those who can see the issue |
| People | those who can see the person, or an issue they report or work on |
| Sprints | those who can see the project |
| Security levels | those who can see the level, or an issue that has it |
| Types, statuses, priorities, resolutions, categories, choices of a field | everyone who is signed in, as elsewhere in the API |
| Disabled choices | those who can see an issue that has one |
| Groups | server administrators, for `membersOf()`, from the existing group picker |

Something hidden gives the same answer as something that doesn't exist: it isn't in the
list, and nothing says that something was left out. An email address finds only
yourself, unless you are a server administrator, and is never shown.

**A name is only suggested when it finds that thing.** Search tries IDs before names, and
takes one of several people with the same name. So the value is the ID where the name
would find something else. People who share a name are shown with their account IDs.
Whether a name is shared is decided only among people the viewer can see. Two visible sprints or
levels with one name are one suggestion, because the name finds both.

**Limits.** At most 255 characters of typed text, 15 values unless `maxResults` asks for up
to 50, and five seconds like every search. The browser waits 150 ms after the last key and
drops answers that arrive late.

**A combobox on the same text field.** Nothing is chosen at first, so Enter searches and Tab
moves on as before. The arrow keys choose, Enter or Tab takes the choice, and Escape closes
the list. It opens on typing or with an arrow key, not when the field gets the focus, because
it would cover the results. The number of suggestions is announced. Keys that belong to an
input method are left alone.

**Failures are silent.** Suggestions are an aid. The list stays closed, and the next key
tries again.

## What changes

- `internal/jql`: a list of what the parser accepts, from its own tables.
- `internal/search`: the two operations.
- `web/src/search`: `scan.ts` finds the place, `suggestions.ts` decides what fits there, and
  `JqlInput.vue` shows it. The mock answers both operations.
- The query field is now a combobox for screen readers and tests.

No migration.

## Tests

Server: each kind of value, what outsiders get, limits, odd characters, and that everything
listed parses. Unit: every place in a query, unfinished quotes, lists, functions and
sorting. Browser: keyboard, pointer, Hebrew, failures, and three languages at 320 pixels.

## Left for later

- Built-in statuses, types and priorities are matched by their English names, which
  JQL needs. The translated name is shown beside them.
- Dates have no suggestions.
- Labels and issues are found by reading all visible ones. With 100,000 issues in one
  project that took up to a third of a second on a laptop.
- A value with a space gets no further suggestions after the space, unless it starts with a quote.
