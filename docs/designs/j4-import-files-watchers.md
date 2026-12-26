# J4 Import files and watchers

[Issue 129](https://github.com/occupysaas/gidora/issues/129) · [Plan](../superpowers/plans/2026-12-26-import-files-watchers.md)

## Why

A large file should never hold up saving the project's text. Members should
find the files and watches they had access to when the project opens.

## Decisions

**A second pass before publication.** Page through attachment metadata and
watch counts in jira_originals. Reading Jira search pages again would cost
requests and could mix two versions of an issue. Use the stored issue key
for watchers and the decimal attachment ID for content. Ignore supplied links.

**Separate file requests.** JSON still refuses redirects. Follow up to three
file redirects by hand over HTTPS. Send credentials only to the site and
use no cookies or proxies. Reject IP literals and check the resolved address
at connect time to exclude private, loopback, link-local and unspecified
addresses. Only tests allow HTTP on loopback. Allow 60 seconds of inactivity
so a long transfer can finish. Retry temporary failures from the start up to
three times with J1's delays. Range requests would need a way to check that
the file was unchanged.

**Use W4 storage.** Keep author, date, cleaned name and checked type. Stream
512 KiB pieces outside transactions. Mark the unfinished row in jira_ids so
a restart can remove just that upload, even if a server upload overlaps.
W4 can also reap it. Publish the file and its attachment mapping together.
Report counts and MiB every 25 files. The check compares sizes with
GIDORA_ATTACHMENT_MB without downloading. Announce zero once. Report large,
403, 404 and wrong-length files by key and printable name. Other errors stop
the run for a retry.

**Keep Jira history.** W4 uses attachment with a local ID and filename on
the changed side. Keep Jira's names, dates and change groups. Resolve marked
IDs against files on the same issue before publication. Keep text alone for
missing files. Upload history would double count additions.

**Watchers grant no access.** For a positive count, read the list and match
people as J2 does, including new inactive accounts. Save explicit watches
and a marker per issue together. Record denied lists too and report 403 once
per project. Report missing or incomplete lists. The check uses counts only.
N1 counts active people with access, including the security level. Never
subscribe the administrator automatically or send events.

## What changes

The command shares the server limit. The importer shares upload storage and
uses existing tables. No routes or schema changes.

## Tests

Compare restart snapshots. Interrupt a stream after a piece. Check empty and
multi-piece files, redirects, size errors, permissions, history and watch
visibility with the fake, PostgreSQL and API reads.

## Left for later

Media nodes stay unchanged. No partial download resume or refresh of finished
projects. J6 checks the assumptions against Jira Cloud.
