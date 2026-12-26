# S4 Board columns

Issue [#71](https://github.com/occupysaas/gidora/issues/71)

## Why

A workflow with many statuses makes a wide board. Teams want to group statuses
and still see every issue.

## Decisions

Keep one column per status until an administrator of the project saves a choice.
Then the choice stays as it is. A status added to the workflow later has no
column, and the board and its settings say so. Adding it to a column by guessing
could hide a mistake. "One column per status" returns to the start.

Store the choice as JSON on the project. A project has one board, and columns
are always read and replaced as a whole. Skip statuses that have left the
workflow when reading, so workflow changes don't have to rewrite boards. They
return to their column if the workflow takes them back.

A column can be empty. A status can be in one column at most.

The backlog keeps its meaning: issues in any To Do status that someone moved
there, whatever column the status has. The columns don't affect it. This way a
change of columns never moves an issue.

Dropping a card in another column asks the server which moves the workflow
offers. With one possible status, use it. With several, ask. With none, say so
and leave the card. Moving within a column keeps the status. The Move dialog
lists statuses rather than columns, so it needs no second question.

The board now sends the ID of a move, not of a status. The two are only the same
in the Default workflow.

## What changes

`GET` and `PUT /rest/gidora/1/project/{projectIdOrKey}/board-columns`, a page at
`/projects/KEY/columns` linked from the board, and the board's configuration.

## Tests

Access, bad names and statuses, a status leaving the workflow, dropping with one
or several possible statuses, hidden issues, phone width and accessibility.

## Left for later

Limits per column and several boards per project. Two people saving at once keep
the last choice.
