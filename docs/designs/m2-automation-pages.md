# M2: Page to manage rules

[Issue 205](https://github.com/occupysaas/gidora/issues/205) · [Plan](../superpowers/plans/2026-12-27-automation-pages.md) · [Guide](../automation.md)

## Why

[M1](m1-automation-rules.md) carries out rules, but only someone who calls the API can set one up. When the
server turns a rule off, nobody finds out why.

**Done means:** whoever administers a project adds, tries, changes, turns off and deletes its rules in
the web app, by keyboard and on a phone. They read in plain words for whom a rule acts, why it
stopped and what to do, and what it did lately.

## Decision 1: a list, and a page for each rule

`/projects/KEY/rules` lists the rules with event, state and person. The page of the project links to it for
people who administer the project. `/projects/KEY/rules/ID` has one rule: what it does, buttons, a trial and the log.
All on one page would mean 20 rules with 100 runs each, and nobody could send a link to one.

Members without the permission read that only administrators of the project see its rules. The server decides that.

**One dialog adds and changes a rule**, as for webhooks. A page of its own for the form would give more room, but the
dialog already asks before anything typed gets lost, and moves of workflows edit the same
actions in one.

## Decision 2: the actions use the editor of moves

`ActionEditor` can already add, change, order and remove actions by keyboard and on a phone, and says each in
words. It gets the two actions that only rules have, "Move to a status" and "Add a comment", and leaves out
"whoever makes the move". A second editor would soon differ from the first.

Everything is chosen from a list: statuses of the project, people who can be assigned issues there, fields, and choices. **What an
action names and what is gone is called "no longer available"**, not by its ID.

## Decision 3: one new operation, for the fields

The lists of fields and their choices are only for server administrators, and most people who
administer a project aren't. `getAutomationFields`,
`GET /rest/gidora/1/project/{projectIdOrKey}/rule-fields`, answers them. It has the fields that a rule can set and that are on
the edit form of at least one issue type of the project, each with the choices of this project. Others would
be refused at each run.

| Instead | Why not |
|---|---|
| Open the lists for server administrators to others | They name projects that not everyone sees |
| Read the forms for new issues, one for each type | They need another permission, and lack fields that are only on the edit form |

Nothing else changes in the server. There is no migration.

## Decision 4: whose rights

The dialog says it first, before any field: the rule will act for you, can do only what you may do, and the
history shows your name. For a rule of someone else it names this person and says that saving takes the
rule over.

**Turning on someone else's rule asks first** and says the same. A button "Take over" does it for one that is on.
Turning off asks nothing, because it changes nothing about the person.

## Decision 5: save, try, turn on

The server only tries saved rules. So **a new rule is always saved turned off**, and its page opens with the trial and "Turn
on". A checkbox "turn on now" would invite people to try it on everyone's issues.

A trial sent with an unsaved rule would be the alternative. It would need another operation, and people would
forget to save after it worked.

The trial offers issues of this project by key or summary. It answers whether the condition matches, shows the changes
as the history does, counts comments, and names the action that would fail. It acts with the rights of
whoever tries. The result goes away when the rule changes.

A rule that is on stays on while it is edited. The dialog says that changes count at once.

## Decision 6: someone else saved it (409)

The dialog stays open with everything that was typed. It reads the rule again. What the person didn't change
now shows what is saved. For what both changed, theirs stays in the form and the other version
is shown below the message. Saving again is made from the version that they have now seen.

"Reload and lose your changes", as in the workflow editor, would be simpler, but a comment of 20 lines is
hard to write twice.

If the rule is gone, the dialog says so and keeps the text for copying.

## Decision 7: a condition that you can't see

With `jqlHidden` the page says that the condition names something hidden, and offers only what
works: turn off, delete, edit. The dialog asks for a condition of one's own. **Empty isn't accepted
silently**, because it would let the rule act on every issue: there is a checkbox for that.

## Decision 8: what the server says

- **Reasons for stopping** have a sentence in each language that says what happened, and one that says what to do. The missing
  permission has its translated name.
- **Free text about an action, a query or a run is English**, after "The server says, in English", as
  for webhooks and searches. It is marked as English for screen readers. Codes for each would be about 60 more messages, and
  a new one would be missing in the web app.
- What can be found out before sending is checked in the page and translated: name, event, number of actions,
  empty values, texts over 10,000 characters.

## Decision 9: the log

It goes back as far as the server keeps it, 100 runs, 20 at a time. Each has its time, a link to
the issue, and what went wrong. The number of the action is given, not its text, because the rule may have
changed since.

**The page always says "for issues that you can see"**, whether runs are left out or not. It shows no count. An empty log
says only that there is nothing to show.

## What changes

- **API and server:** `getAutomationFields` in `internal/automation/fields.go`.
- **Web:** `web/src/automation`, two routes, a link on the page of the project. `ActionEditor` and `actions.ts` learn the
  actions of rules. The changes in the history move to `ChangeItems.vue`, so that the trial shows them alike.
  `IssuePicker` can search in one project.

## Tests

Server: who may read the fields, fields that aren't on a form, in the trash or in another project, choices of the
project. Units: texts and drafts of the new actions, what was changed, joining two versions. Browser: add,
try, turn on, order by keyboard, edit, take over, 409, hidden condition, each reason, log, failures, width
and accessibility in three languages.

## Left for later

- Schedules (M3) and messages (M4): another entry in the list of events and of actions.
- A count of runs, or a message when a rule is turned off.
- Copying a rule, also to another project.
- Codes for the messages of the server, to translate them.
