# R6 Reports on dashboards

[Issue 203](https://github.com/occupysaas/gidora/issues/203) · [Plan](../superpowers/plans/2026-12-27-report-gadgets.md)

## Why

A team wants to see work in several projects together and open the full report
when a number needs explaining.

## Decisions

Keep one gadget per chart. Split the burndown out of its page. Give the three
progress components the answer on a dashboard so that the dashboard controls
when to ask. Drawing the charts again would risk different numbers. Keep the
table button, the reader's time zone, the note about visibility and the same
axes in Hebrew. Leave long lists to the full report. Add no motion.

Save IDs in the R5 config. A board chooses its whole project because R2 and R3
ignore board filters. Use the live board list so an archived project drops out
even though its page still opens. Start with the active sprint. The last closed
one comes from the closed list in completion order. Check a fixed sprint against
the project before showing it. Prefer estimates where available. Start with
90 days, all categories or weeks for a saved filter. Save a status by ID only.
An imported status with only a name can be picked on the full page. Saving
names would disclose them to everyone who can read the settings.

Ask as the reader every time. Show no name or link for inaccessible sources.
Say what is missing, with the same message for hidden and deleted sources.
Explain empty results without identifying the source. Suggest editing to the
owner. The full report link carries the resolved sprint and the chart choices.

Refresh all kinds together on opening, on request and when returning after
five minutes away. Show when the refresh began. A timer would spend database
time even while nobody was looking. Start within 300 pixels of the screen, with two
gadgets at a time and one request at a time for each. Share identical reads within one dashboard refresh.
Discard old work on refresh and on leaving.

## What changes

Add the status module to both catalogues. Use existing operations, locks and
properties. No new queries, administration writes or migration.

## Tests

Check a reader outside the project, invalid modules, owner edits, settings,
shared requests, retry, lazy loading, full links, tables, narrow screens and
accessibility in English, German and Hebrew.

## Left for later

New reports, polling and persistent choices for statuses without IDs.
