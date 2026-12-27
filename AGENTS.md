# Agent instructions for Gidora

Read [CONTRIBUTING.md](CONTRIBUTING.md) and [CLEAN_ROOM.md](CLEAN_ROOM.md)
before changing anything. The maintainer is the GitHub user `thomasmeadows`.
Only the maintainer confirms claims and works on `maintainer-only` items.

## At session start

If the person has named a task, do that. Otherwise list the roadmap items and
ask which to work on, free items first:

```bash
gh issue list -R occupysaas/gidora --label path --state open --limit 100 \
  --json number,title,labels,assignees,comments
```

Work out each item's status with the rules in
[docs/paths/README.md](docs/paths/README.md#free-items). If the command fails,
say that claim status is unknown.

## On the chosen item

1. Comment `claiming` on its issue. If the person is the maintainer
   (`gh api user --jq .login`), add the `claimed` label and assign them
   instead. Never add labels for anyone else.
2. Read the brief, settle its open decisions in a short design, then build.
3. When it merges, `Closes #<issue>` closes the issue. If work stops, comment
   where it stands, and `released` if the person isn't coming back.

## Rules that are easy to miss

- **Never run test suites locally.** They run in GitHub Actions. Formatting,
  type checks and builds are fine locally.
- **Never add a required test that measures time.** Checks of speed are
  optional and started by hand: see [CONTRIBUTING.md](CONTRIBUTING.md#rules).
- Wait for a CI run with a blocking command such as `gh run watch`, not by
  polling it repeatedly.
- Never open Jira's UI code, and never use an Atlassian account unless the
  maintainer asked for it in this session.
- Never put credentials, a Jira site address or account details in files,
  tickets or logs.
- Ask the maintainer before using a source that
  [CLEAN_ROOM.md](CLEAN_ROOM.md#permitted-sources) doesn't list, and before
  changing that file.
