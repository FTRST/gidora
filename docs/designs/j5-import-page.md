# J5 Import from Jira in People

[Issue 130](https://github.com/occupysaas/gidora/issues/130) · [Plan](../superpowers/plans/2026-12-26-import-page.md)

## Why

An administrator should be able to review and move projects without a shell
or a private spreadsheet. A long import must survive closing the browser.

## Decisions

**Use the sign-in settings rule.** Every request needs an active administrator
session, including reads of personal data. Refuse personal API tokens. Check
the administrator again at start. Keep the usual cross-origin protection.

**Ask again for the token.** List, check and import each use a fresh token
in memory. Clear the field on send and release the client when work ends,
including stop and shutdown. Gidora has no encryption key. A database copy
shouldn't open someone's Jira. Keep the site, login address, selected keys,
starter, times, step, report, progress and people in one current row. Clear
people on success or discard. Discard leaves imported records alone.

**Limit outgoing connections.** Accept just HTTPS and one DNS label under
atlassian.net, without a port, path or user. Share the direct file transport
and its address check at connect time. JSON still refuses redirects. The
command keeps its wider choice of HTTPS sites.

**One worker per database.** A session advisory lock covers checks and
imports across processes. A missing lock means paused even after a crash.
A timeout would mistake a slow Jira for a dead server. Use a run ID to
reject stale actions. A stop flag reaches the owner through the database.
Cancel and wait within server shutdown. Repeat interrupted checks. Resume
imports with J2's ID mappings and count saved issues and files there.

**Review before starting.** Filter projects and people. Show unavailable keys
and the reason. Preview address matches before confirmation. Saved site
mappings win. Leave blanks for inactive accounts. Explain Default permissions,
inactive accounts and originals in backups. Keep English command output and
send codes and arguments to the page. The J1 counts for future custom
fields and sprints appear under what stays behind until J3 imports them. Poll every two seconds in visible tabs
during work. Announce step changes and ten percent intervals. Link to the
projects and People on completion.

## What changes

Add GET and POST under /rest/gidora/1/jira-import, a run table, structured
reports and a page under People in all five languages.

## Tests

Check sessions, sites, secret handling, code coverage, concurrent servers,
stop, shutdown, lost locks and resume. Playwright normally starts the shipped
binary. Run a separate loopback command with the in-memory Jira transport
and an isolated schema for this spec. This keeps test switches out of Gidora.
Check each step with axe at desktop and phone sizes.

## Left for later

Scheduled runs, automatic restart with stored credentials, undo and a history
of checks. J6 compares with a real site.
