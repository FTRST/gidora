# H5. Which kinds of apps are possible

[Issue 212](https://github.com/occupysaas/gidora/issues/212) · A study, no code. As of 2026-12-27.

## Short answer

- **Programs that run outside Gidora work well**, with the documented API, sign-in for someone (H3) and
  webhooks (H1). Most tools that connect a tracker with something else are of this kind.
- **Apps built to be installed in Jira Cloud can't run here**, and shouldn't be a goal.
- **A program may show things on Gidora's pages as data, not as its own page.** Gidora draws what the
  program sends. Frames with a program's own page stay out for now, and code of others never runs in the
  server or in the app.

## What this study used

The two public API descriptions that the [contract](../../api/openapi.json) comes from, Gidora's own
designs, and open standards. What the descriptions say about installed apps is quoted here in our own
words. The documentation of how such apps are built isn't on the list in
[CLEAN_ROOM.md](../../CLEAN_ROOM.md#permitted-sources), so it wasn't read, and nothing here claims to know
more about it.

## What programs can do

| Kind of program | How | State |
|---|---|---|
| A script or a command-line tool | API token of a person | Works |
| A web service that acts for people | [OAuth](h3-oauth-apps.md): the person sees what it may do and can take it back | Works |
| A program that reacts to changes | [Webhooks](h1-webhooks.md) that an administrator sets up. H4 lets a program register its own | Works, H4 is being built |
| A build server, a code host | A26: commits, builds and deployments shown on issues | Being built |
| A program that keeps its own data with an issue | A15: stored properties | Being built |
| A link to a page elsewhere | [Web links](a11-web-links.md) | Works |
| Something that people would otherwise do by hand | [Rules](m1-automation-rules.md), also with web requests (M4). No program needed | Works |

**What they can't do today:**

- **Act without a person.** Every token belongs to someone. If that person leaves, a build server stops
  reporting. People will create accounts that nobody uses, with passwords that everybody knows.
- **Show their own result on an issue**, apart from a link, a comment or a field that anyone can change.
- **Be started from an issue.** A person has to go to the other program.
- **Hear of everything.** Webhooks have no events for links between issues, versions or stored properties.

## Apps made for installing in Jira

The API descriptions contain operations for two kinds of installed apps. By their own words, only such an app
can call them: its own stored data, modules it adds while running, custom fields it declares, changes
to forms, functions for JQL, checks on workflow moves. They make sense only together with the format in which
an app describes itself, a way to install it, and the pages and code that it brings.

One of the two kinds calls the API from inside the vendor's own hosting. Gidora can't offer that. The
other lives on the app's own server and puts its pages into the product.

**Not worth it, for four reasons:**

1. Their formats aren't documented in a source that the clean-room rules allow. Using them needs the
   maintainer's decision first, for each source.
2. Operations alone wouldn't be enough. An app would also expect the same places on the page and
   the same scripts in the browser. That is the interface that Gidora must not copy.
3. The operations include some for moving from the one kind to the other. We would build for a target that moves.
4. Most apps of this kind come with the terms of a paid marketplace. Users couldn't bring them along anyway.

These operations stay out of the contract, and a program gets a plain 404. That is better than an
operation that answers and does nothing.

## Showing something of a program on a page

Four ways, from the safest to the most powerful.

### 1. A link

There already. Costs nothing, and tells the program nothing until someone clicks.

### 2. Data that Gidora draws (recommended)

The program sends a small card for an issue: a title, a state such as "good" or "needs attention", up to ten
lines of name and value, and a link. Gidora draws it like everything else.

- **Safe:** text is text. No scripts, no remote pictures, nothing loads from elsewhere when an issue is
  opened. The program doesn't learn who looks at what, or when.
- **Fits:** dark mode, phones, screen readers and right to left work without the program doing
  anything. Only its own words aren't translated.
- **Fails well:** if the program is down, the last card stays, with its age.
- **Limits:** no input, no charts, no live view. For these there is the link.

A26 does the same for builds and commits. A card is the general form of it.

### 3. A frame with the program's own page (not now)

The program registers an address, and Gidora shows it in an `<iframe>`. Technically it can be done with some safety: the
`sandbox` attribute, a separate origin, an exact `frame-src` for registered addresses only, and a short-lived signed
statement of who is looking. But:

- Each view of an issue tells the program its key, the person's address on the network and the time. That also holds for people
  who never agreed to the program.
- A frame can imitate a sign-in form. People can't see where Gidora ends.
- We couldn't promise anything about keyboards, screen readers, languages or dark mode, and all of them are
  checked for our own pages.
- `Content-Security-Policy` now allows nothing from elsewhere. That one line keeps many mistakes
  harmless, and a frame is the first exception.

If cards turn out to be too little, this is the next step, with its own design: off by default, one
frame that opens only on a click, for administrators to allow for each project.

### 4. Code of others in the server or the app (never)

A plugin would see all data of all projects, could skip every permission check, and would break with every
new version. A program of its own with documented operations can do the same work with only the rights
that it needs.

## What each way is allowed to see

A rule for all of them, so that later items don't decide it anew: **a program never sees more than the person or the account that it
acts for, never learns that something hidden exists, and its access ends at once when it is taken back.** H3 has the one
place where this is checked. Nothing here needs a second one.

## Proposed items

For the maintainer to decide. Nothing here is on the roadmap yet.

| Item | Size | Needs | Why |
|---|---|---|---|
| **Programs with an account of their own.** An administrator creates one, gives it roles like a person, and it signs in with its secret (RFC 6749, 4.4). It can't use the app, has no email, and its changes carry its name | Large | H3, A22 | Without it, A26 and every build server depend on one person's access |
| **Cards of programs on issues**, as described above | Medium | the item above | The safe answer to "show it on the issue" |
| **Start a program from an issue.** A program names a button. A click sends it a signed request with the issue's key and who clicked, and it answers with a card or a message | Medium | cards, H4 | Saves the way to the other program |
| **Fields that only a program changes**, for example a price from another system. People see them and can search for them | Medium | programs with accounts | Until now anyone who edits the issue can overwrite them |
| **More events for webhooks:** links between issues, versions, stored properties | Small | H4, A15 | Programs otherwise have to ask again and again |
| **An example program and a guide**, small, with no dependencies, tested in CI against each version | Small | H3, H4 | Shows that the documented way really works |

**Suggested order:** the account for programs first. The example program can start at once.

**Not proposed:** frames, plugins, a marketplace, and running apps that were made for Jira.
