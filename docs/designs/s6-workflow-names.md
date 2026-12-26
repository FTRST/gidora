# S6 Rename workflows, and safe saves

Issue [#133](https://github.com/occupysaas/gidora/issues/133) · [Plan](../superpowers/plans/2026-12-26-workflow-names.md)

## Why

A workflow kept the name it was created with. Two people who changed a project's
workflow, its board columns or a shared status at the same time didn't notice: the
last one won.

## Decisions

**Renaming is an operation of our own.** The documented `updateWorkflows` has no name
field and no other documented operation renames one. A name field added to
`updateWorkflows` would need the whole graph for a new name, and other servers would
ignore it. So `PUT /rest/gidora/1/workflow/{id}/name` takes a name and the version the
person saw, and returns both as they are now. Server administrators only, with the rules
for a new workflow: 1 to 255 characters, unique ignoring case. A bad name is a 400 at the
field `name`.

**A rename raises the version.** An editor that is open elsewhere is then told, like after
any other change. A draft in the editor that renames stays as it is and continues from
the new version.

**Default can be renamed.** New projects, deletion and the web app find it by its ID.
Only a test finds it by name.

**Compare what the person saw, without new columns.** A revision for each project and
status would need a migration and have to be raised by every change, including the
import. The values are small, so the request carries them, and the server compares
them under the locks that the change takes anyway. Changing something there and back is
no conflict, because nothing is lost.

| Change | The request carries | Compared with |
|---|---|---|
| Project's workflow | `seenWorkflowId` | the assigned workflow |
| Board columns | `seen`: `automatic` and `columns`, as read | what reading gives now |
| Shared statuses | `seen` for each status: name, description and category | the status |

If they differ, the answer is 409 and nothing changes. The comparison comes before other
checks, because a stale page is often the reason for the other mistakes too. The first
two are optional in our own operations, so existing scripts keep working.

A workflow change that alters the columns counts as well, such as a renamed status while
each status has its own column. The person would otherwise save columns that they never saw.

**Shared statuses get their own operation**, `PUT /rest/gidora/1/statuses`, where `seen` is
required. The documented `updateStatuses` accepts unknown fields in a status and ignores
them. An extra field there would look like protection to a client that misspells it, or
that talks to Jira. A header would have to carry names in any script. `updateStatuses`
stays as documented and overwrites.

**The editor still saves the graph first**, with new statuses, and shared edits
afterwards, as [S3](s3-workflow-editor.md) explains. If the second save gets a 409, the page
says that the workflow was saved and the shared edits weren't, and keeps them in view.
Before, the editor quietly merged a rename by one person with a new category by another.
Now the second person is told. What they saw is remembered until their edit is saved, so
trying again after another failure can't overwrite either.

**After a conflict only loading helps.** The page keeps what was typed, says what
happened, and replaces Save with a button that discards the changes and loads the current
version. An "overwrite anyway" would be the old behavior with one more click.

**Imports from Jira** compare the version of their workflow for every page. A name means
nothing to them, so a rename also raises the version that an unfinished import expects.
Both sides take the same lock. Any other change of the workflow still stops the import.

## What changes

Two operations, two optional values and no migration. Rename in the workflow editor.
Conflict messages in the editor, in the dialog that switches a project's workflow and on the
board columns page.

## Tests

Renaming: access, length, uniqueness, stale versions, Default, an open editor and an
import. Each save: stale, current and without the value, also two at once. In the browser: a
conflict keeps the typed text and loading shows the current version.

## Left for later

Showing who changed what, and merging. Drafts are [S10](../paths/README.md).
