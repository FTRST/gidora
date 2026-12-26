# B6 Choose the sprint on an issue

[Issue 162](https://github.com/occupysaas/gidora/issues/162) · [Plan](../superpowers/plans/2026-12-26-sprint-field.md)

## Why

People can schedule work while writing or reading an issue without finding
the same issue again on the backlog page.

## Decisions

Sprint belongs to scheduling. Screens cannot hide or require it. Show the
choice to people with SCHEDULE_ISSUES when the project has an active or
future sprint. Use backlog order and offer Backlog first. Keep closed
sprints as text. Readers without that permission still see the names.

The create operation takes a map of fields. Use the numeric sprint ID like
a sprint custom field, under Gidora's existing key `sprint`. A site-specific
custom field number would clash with fields people create here. Omit it for
Backlog. Check the grant and destination under the project lock before the
insert. Creating then moving could leave an issue in the wrong place and
would add a second event. Keep the normal starting rank and creation event.

On the page use the existing sprint and backlog moves without a rank anchor.
That preserves project order, sprint history and the usual notification
rules. Finished issues can move too. Backlog clears the current sprint.
An issue still in the Done category can then be absent from both lists if
a closed sprint finished it or the project leaves finished work out.
Read the issue again to get its current links and history.

## What changes

Share the backlog's paged sprint list. Clear the draft choice on a project
change. Refresh choices after a refused destination and keep other draft
fields. No new route or migration.

## Tests

Check private projects, grants, wrong projects, stale destinations, issue
numbers, closed history, project changes and narrow translated forms.

## Left for later

Screens for sprints, Edit all and choosing several sprints at once.
