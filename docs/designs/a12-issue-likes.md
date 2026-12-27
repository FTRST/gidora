# A12 Votes on issues

[Issue 221](https://github.com/occupysaas/gidora/issues/221) · [Plan](../superpowers/plans/2026-12-27-issue-votes.md)

## Why

Teams can rank requests by support without asking people to follow updates.

## Decisions

- Anyone who sees the issue can vote once, even the reporter. Small teams
  would lose useful votes by excluding reporters. Only the caller can act.
  Voting is always enabled for signed-in readers.
- Keep votes when a resolution is set, but freeze changes until reopening.
  Check the resolution itself so custom workflows work. Use the published
  invalid request (400) for a duplicate or resolved add and missing vote
  (404) for a missing or frozen removal. At 50,000 stored votes refuse
  another with 413. Counting stored rows keeps restoration within the limit.
- The published list permission covers voters and watchers together. Like
  watchers, everyone with issue access sees names on demand. Adding a grant
  just for voters would split that rule. Hide inactive people and those
  without access everywhere. Keep their rows so access restores their votes.
  A server administrator may have access without a shared project. Count
  that vote, but limit names and voter searches to the reader’s directory.
- Store one row per vote. Use one ordered array of visible IDs for reads
  and search. A stored total would drift with security and membership.
  Compare votes as a number including zero. Compare voter like watcher,
  including group functions and skipping empty sets on negatives.
- Use immediate actions and announce the result. There is no draft.
  Votes never edit an issue, add history, start watching, notify or run rules.

## What changes

Add the table and the three votes operations. Use writable to lock project,
schemes, groups, roles, screen revision and issue before the workflow and
reread. Change only vote rows after that. Add a read-only issue field,
search column, JQL comparisons, sorting and suggestions. Show the count,
choice and people beside watching. Mirror them in the mock.

## Tests

Check hidden issues, Viewers, repeats, resolution, access changes, unchanged
issue data, field selection and search. Check the list, keyboard and phone
layout in English, German and Hebrew.

## Left for later

Comment voting and a site switch. Jira import still reports votes left behind.
