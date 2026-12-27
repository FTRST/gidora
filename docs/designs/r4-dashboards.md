# R4 Dashboards in the server

[Issue 201](https://github.com/occupysaas/gidora/issues/201) · [Plan](../superpowers/plans/2026-12-27-dashboards.md)

## Why

People need to put several reports together and share the arrangement. Each
reader must still get reports with their own rights.

## Decisions

Follow [A13](a13-shared-filters.md). Check membership on every read. A saved
list of readers would go stale. A dashboard starts private unless its owner
supplies shares. Only owners change it. Reject edit grants and public links.
A star belongs to its reader, survives loss of access and counts only for that
reader. Add PUT and DELETE under `/rest/gidora/1/dashboard/{id}/favourite`
because the published operations only read stars.

Owners can give dashboards to active people they can see. Administrators
can also give away shared dashboards, even after the owner leaves. The search
option `overrideSharePermissions` shows them the same limited details as A13.
It never opens gadgets. Transfers keep shares. Reject automatic renaming so
the recipient knows which dashboard they got. Names are unique per owner
ignoring case. Limit each person to 500 dashboards, each with up to 50 shares.
Trim names to 1–255 characters. Limit descriptions to 10000 characters.

A copy is private with fresh IDs. Copy settings and titles as supplied.
Anyone with access can read those, so never fill in a name, count or result
from a referenced ID. Only five local modules are available, for filter
results, sprint burndown, velocity, created and finished issues, and text.
Use up to 32 properties per gadget, 255 bytes per key and 32768 bytes of
JSON per value. Keep JSON intact to preserve numbers.

Use three columns from zero and consecutive rows from zero. The source
schema uses descriptions as field names. Use `column` and `row` so clients can send coordinates.
Insert at a position and shift neighbours instead of overwriting. Limit
dashboards to 50 gadgets so reordering a column stays small.

Lock dashboards in ID order before A13's projects, groups and roles, then
the recipient and child rows. Check access after locking. Apply a bulk request
of up to 100 as one transaction so a failed change never leaves half a team
with access. Read lists and settings in one snapshot. Delete permanently.
Project trash suspends a grant. Foreign keys clear grants on permanent
deletion and clear dashboards when demo accounts are reset.

## What changes

Add dashboard tables, visibility function, HTTP routes, contract types and
mock operations. Reuse the filter share checks and presentation.

## Tests

Check access loss and recovery, private copies, settings, ordering, invalid
requests, ownership, bulk rollback, stars, limits and both list shapes.

## Left for later

R5 builds the page. R6 resolves references with the reader's rights. No
external modules, archive, automatic refresh or dashboard trash.
