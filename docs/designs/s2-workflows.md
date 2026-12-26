# S2 Workflows and transitions

## Why

Teams need different moves and starting points while keeping shared status names searchable.

## Decisions

Use one workflow per project across issue types. Separate schemes would complicate
type changes. Apply a whole graph at once with a version check. Drafts would need
another publication step. The initial move chooses the starting status in any
category, so S1's fallback and requirement for a To Do status go away.

Store ordered membership with foreign keys and the moves as one JSON array.
Clients replace the whole graph and only membership needs a reverse lookup.
Resolve local references to status IDs on write. Check reachability from the
initial target, including global edges. Omit moves back to the current status.

Serialize infrequent administrative writes with a transaction advisory lock.
Lock visible projects in ID order, then workflows, then affected issues.
access.Require and ranking take one project before issues. They never need
another project to finish a valid move. Creation and edits take a shared
workflow lock after access.Require. Ranking must retry a stale category read
even if a category change left the issue on the board. Lock the status for
share in the serializable transaction. Avoid locking foreign issues in a
rejected mixed batch.

## What changes

Default includes every existing status and global moves. Projects reference
it by default. No workflow data depends on an account. Administrators can
replace shared graphs or switch a visible project. Require replacements for
used removed statuses and record status and location together. Category
changes also return ineligible backlog issues to the board. Board columns
and project lists use workflow order. Searches keep the global catalog.

## Tests

Exercise hidden projects, roles, stale writes, disconnected graphs, mappings,
history, backlog eligibility and a move racing a removal. Check mock replies
against the contract.

## Left for later

S3 edits workflows, S4 groups columns and S5 adds conditions. A future trash
restore must reconcile archived issues with the current graph before showing them.
