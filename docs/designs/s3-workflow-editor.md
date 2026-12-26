# S3 Workflow editor

## Why

Administrators need to change what happens to issues without writing API requests.
Members need to know which workflow their project uses.

## Decisions

Use an ordered list with up and down buttons. A diagram needs another keyboard
interface and a table is hard to read on a phone. Show destinations at each
source. Edit each named move at its target, with either all sources or checked
sources. Keep parallel moves separate and keep their IDs. New statuses start
with a global move. Choose the start independently of order. Removing it
moves the initial transition to the first remaining status. Drop moves to
removed statuses and directed moves that have lost all their sources.

Keep one local draft. Save new statuses with the versioned graph using local
references. Save changed shared statuses afterwards through updateStatuses.
Doing this first could change other workflows even when the graph is stale.
If the second call fails, keep the edits against the new version for retry.
Shared names and categories have no version check.

Ask for every lost status, even if unused. This avoids counting issues or
guessing a destination. Use one replacement across projects and issue types.
Show the number of visible projects before saving.

The project assignment read also returns the assigned name. Members cannot
read the global list. Keep the rest of the graph private to administrators.
Use the same read in small batches for the visible projects on the list.
This costs one request per project but needs no new operation.

## What changes

Link Workflows beside People. Administrators copy a graph or start with one
status, edit it and delete unused workflows except Default. Project settings
show the name and let server administrators switch workflows.

## Tests

Check member access, hidden projects, disconnected cycles, move identity,
stale saves, replacements, phone width and accessibility in both directions.

## Left for later

Workflow updates have no name field. There is no rename, diagram, server draft
or move condition. Assignment and shared status edits lack version checks.
