# A26. Development on issues

[Issue 235](https://github.com/occupysaas/gidora/issues/235) · [Guide](../development.md)

## Why

A team can follow a change from review to deployment without giving Gidora
access to its repository.

## Decisions

None of the fifteen operations declares current OAuth scopes. Add
`send:gidora-development` to H3. Only an administrator can offer it, and
a person must grant it. Neither a personal token nor a session identifies
a sending program. Keep code and refresh exchanges. A CI with read-only
secrets needs a trusted helper that serializes refreshes, saves the rotated
token and supplies short-lived access. A small local token broker could do
that later. Don't add another credential flow.

The program owns its data across grants. Stopping it ends access. Removing
it clears data in batches. Use H3's existing audit of scopes and record
repository and property deletions by program alone.

Finish writes before answering 202. Lock the active program first to order
writes and enforce its quota. Compare sequences per entity, independently
of repository metadata. Equal updates do nothing. A delete can set an
inclusive upper bound on stored sequences. Keep repository metadata while
newer children survive. Hash each property pair for subset matching.

Only resolve explicit issueKeys and issue associations, including numeric
IDs in issueIdOrKeys. Use the person's view of live issues, lock matching
issues in ID order after the program, and store links by ID. No project
changes or other locks on project settings. Do not infer links from prose,
nested commit snapshots or repository names. Keep unresolved input for
the program. Always return empty unknown lists, even for visible keys.
Recheck issue access on display. Show supplied names without account
matching. Drop email and avatar fields. Never fetch a link.

Bound requests to 1 MiB, 100 repositories or runs, 1,000 children,
400 per kind per repository, 500 associations per entity and 5,000 per
request. Legacy build and deployment keys stop at 100. Keep 10,000
records per program, at most half of them repositories. The oldest builds, commits
and so on make room for new ones, or a build server would stop working one day.
Allow 1,000 links per issue. Silently skip excess
links so a full issue cannot be detected.

Load five lists separately from issue content, commits last. Return up to ten per kind
and page commits. Put open reviews first. Use build number per pipeline
and deployment time per environment across pipelines. A gate check for
a known deployment says allowed because Gidora imposes no gates.

## What changes

Register the software operations and a private issue summary. Add tables
for program data and links. Show the scope and its privacy implications
at registration and consent, and explain withdrawal. Add a curl guide.

## Tests

Exercise delegation, private and missing issues, ordering, deletion,
unsafe links, partial rejection and withdrawal. Check phone layouts,
keyboard paging, failure and accessibility.

## Left for later

No repository reads, events, rules, history, notifications, gates or JQL.
