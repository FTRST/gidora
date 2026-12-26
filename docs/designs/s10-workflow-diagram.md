# S10: Workflow diagram and drafts

Issue [#137](https://github.com/occupysaas/gidora/issues/137) · [Plan](../superpowers/plans/2026-12-26-workflow-diagram.md)

## Why

The editor lists every status with its moves. That is complete, but nobody sees the
shape of a workflow with eight statuses in it. And each save counts at once, so a
larger change to a workflow in use has to be finished in one sitting, by one person.

**Done means:** a server administrator can look at a workflow as a picture, by pointer,
keyboard or screen reader, and can prepare a change over days before publishing it in
one step.

## Decision 1: how the picture is laid out

**Our own small layout, without a dependency.** `layout.ts` is a pure function from a
workflow to boxes and lines in whole grid cells.

- The starting status is on top. Every other status is one row below the lowest status
  before it that leads to it. "Before" comes from walking the moves from the start, in the
  workflow's order, so a loop back never pushes anything down.
- Statuses that can only be entered from any status come below the start, and
  unreachable ones at the bottom. A row has at most three boxes and then wraps.
- Lines leave a box at the bottom and enter at the top. They run in lanes between
  the rows and beside the boxes, never through a box. All lines to one status join and
  share one arrowhead. A dot marks where lines join. Lines that only cross have none.

| Alternative | Why not |
|---|---|
| A layout library | A new dependency for at most 50 boxes. Text measuring and right-to-left would still be ours. |
| Shortest path for the rows | A shortcut from the first to the last status would put the last one beside the second. |
| Positions that people drag | Out of scope, and the API ignores layouts. |

**CSS grid instead of SVG.** The cells become grid tracks and the lines are borders. Rows
grow with their text, so names of any length, larger text and zoom need no measuring,
and Hebrew mirrors by itself. Forced colors keep borders.

## Decision 2: what the picture shows

Each box has the name and the category in words, and says "Starting status", "From any
status" or "Unreachable" where that applies.

- A move from any status is a mark on its target. Lines from everywhere would hide the rest.
- A move from a status to itself isn't drawn, because nobody is ever offered it. The list
  still has it.
- Move names aren't on the lines. They have up to 255 characters and mostly repeat the
  target. The moves of the chosen status are listed under the picture.

## Decision 3: using it

The diagram is a view of the list. The boxes are a `listbox` with one tab stop: arrow
keys, Home and End choose a status, and a screen reader hears its name, category, marks
and where it leads. The chosen status has thick lines to where it leads. Under the picture
are a button that goes to the status in the list and one for each of its moves, which opens the
move's dialog. A tree or a real graph pattern would need more keys to learn.

**Closed at first**, for everyone, behind a "Diagram" button. The list can do
everything, and on a phone a picture would push it far down. Until the page is reloaded,
the choice also holds for the next workflow. The server doesn't remember it.

It is drawn from what is being edited, so it includes unsaved changes. Wide pictures
scroll inside their own area. Nothing is animated.

## Decision 4: where drafts live

One table, `workflow_drafts`, with one row for each workflow: the draft as JSON, the version of
the workflow it is based on, a random revision, who saved it last and when.

A draft row in `workflows` would need every reader, such as moves, boards, imports and the
published API, to leave it out. Here nothing that moves issues can meet a draft.

**Statuses that only a draft has stay in its JSON** and get an ID when it is published. A row
in `statuses` would show them to everyone in searches and forms. Changes to shared
statuses stay there too, together with what the person saw.

## Decision 5: operations

Our own, for server administrators only. The published API has nothing for drafts.

| Operation | |
|---|---|
| `GET /rest/gidora/1/workflow-drafts` | All drafts, each with its problems |
| `PUT /rest/gidora/1/workflow/{id}/draft` | Saves it. Needs the revision that the person saw |
| `DELETE /rest/gidora/1/workflow/{id}/draft?revision=` | Discards it |
| `POST /rest/gidora/1/workflow/{id}/draft/publish` | Publishes it |

A wrong revision gets 409. So does a draft that appeared or went away meanwhile. The revision
is random because a counter would start again after a draft is discarded.

## Decision 6: incomplete and stale drafts

Saving a draft checks its form like saving a workflow does: known rules, one start, moves
between statuses that it has. What can be repaired later is accepted and listed as a **problem**:

| Problem | Repair |
|---|---|
| A status was deleted | Remove it, and add another |
| The name of a new or renamed status is taken | Choose another name, or the status that has it |
| Someone changed a shared status that the draft changes too | Take over the current one, then edit |
| A status can't be reached | Add a move |
| A screen, role, group, field or choice was deleted, or a value doesn't fit | Edit the move |

The server finds problems with the same code that checks a workflow being saved, each time
the draft is read. Statuses without a replacement are no problem until publishing.

**A newer published version** makes the draft stale. Publishing it gets 409. The page says so,
links to the published version, and offers to keep the draft as it is. That choice is saved
with the draft. Publishing then replaces the newer version knowingly, unless it has
changed once more. Merging two graphs automatically would be guesswork, and throwing
the draft away would punish the careful person. A rename changes no graph, so it moves the
drafts along with it.

## Decision 7: deleting what a draft names

**Drafts don't block.** A forgotten draft would otherwise keep a role or field alive, and the
person deleting it would have to edit someone's unfinished work. The draft gets a problem
instead. Deleting a workflow deletes its draft, and the dialog says so.

## Decision 8: publishing

One transaction under the locks of a normal save: it reads the draft, compares both versions, looks for
problems, then runs the code of `updateWorkflows` and of the shared status edits, and
deletes the draft. Statuses, issues and history change together or not at all.
A replacement for a status that no longer needs one is ignored.

## Decision 9: in the app

`/workflows/{id}` is the published workflow, with "Save" and "Save as draft". If there is a
draft, it names who changed it and when, and links to it. `/workflows/{id}/draft` is the same
editor on the draft, with "Publish", "Save draft" and "Discard draft". Publishing saves unsaved
changes to the draft first, so what is on the page is what gets published.

"Save as draft" stays available after a conflict on "Save". The work is then kept as a draft
based on the older version, instead of being lost by reloading.

## Tests

- Unit: layout with loops, both directions, self moves, unreachable statuses, 50 statuses, no
  overlaps, no line through a box, the same result twice. Which problems remain while editing.
- Server: access, conflicts, two saves at once, each kind of stale draft, publishing with replacements and
  new statuses, a failed publish that changes nothing, moves that ignore the draft.
- Browser: the diagram by keyboard, draft, publish, discard, conflict, three languages at 320 px with axe.

## Left for later

- Comparing a draft with the published workflow, and several drafts for one workflow.
- A diagram for people who aren't server administrators.
