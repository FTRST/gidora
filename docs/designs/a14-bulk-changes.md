# A14 Change many issues at once

[Issue 222](https://github.com/occupysaas/gidora/issues/222)

## Why

A search can find a whole release's work. People should be able to change
those issues together, leave the page and come back to see what failed.

## Decisions

- Freeze up to 1,000 IDs at submission. Resolve visible keys once and
  collapse aliases. Missing and invisible entries both fail without a key.
  A second active job for the same person gets 409. Queuing it might repeat
  an accidental second click.
- Keep work in Postgres. Take transaction advisory lock 712409 first, then
  the job row, then the usual single issue locks in their usual order.
  One issue and its result commit together. A crash rolls both back.
  Use a savepoint so a refusal can be recorded. Check the active account
  and current grants each time. Cancellation waits for the current row.
  Neither stopping nor disabling an account undoes completed work.
- Only the starter sees progress. Recheck visibility before showing a
  failure. Keep finished jobs for 14 days. A recent jobs operation lets
  people return from another browser without keeping private data locally.
- Keep history and workflow actions. As in M1 and H1, skip automation and
  webhooks. Collect N2 recipients while changing issues and deliver one
  summary per recipient on finishing, including partial runs. Respect the
  notification switch. Watching and deletion are silent as usual.
- Use synchronous independent requests for creation (50), fetch (100)
  and watch checks. Their callers need results immediately.

## Details from implementation

The form uses the first selected issue's choices. Listing all projects'
choices would mix unrelated components and field contexts. Limit moves
to those with the same ID, name and target across the selection. Check
the transition again when saving. Return the latest 20 jobs and let a
direct link open any unexpired job.

Closing a sprint has no summary to reuse. Keep the usual inbox checks by
attaching each summary to one visible issue. Prefer one with email enabled.
Recheck the IDs in the search link at read and delivery. Losing access to
the first issue can hide the summary. A separate inbox would duplicate
read state, retention and mail scheduling.

## What changes

Search offers checkboxes on rows and cards, selection of loaded issues or
the first thousand results, and a dialog for action, values and review.
Show the count again before deleting. A separate page shows jobs and failures.

## Tests

Exercise restart, conflicting submissions, cancellation, lost access, bad
fields, partial results and private progress. Cover keyboard selection,
review and progress at narrow widths and in Hebrew.

## Left for later

Undo and moving between projects. The single issue API cannot do that move.
