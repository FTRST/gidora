# Q3: Search page

Issue: [#16](https://github.com/occupysaas/gidora/issues/16)

## Decisions

Keep JQL in the address. Read the server's parse tree to fill the controls.
Show the query alone if a control would lose part of it. Keep the sort when
changing a control. Start with all visible issues, newest first.

Use the same query for count and results. Cancel old requests when the
address changes. A bad page token takes the reader back to the first page.

## Left for later

- Suggestions while typing JQL.
- Header search. The phone header already has to hide the create button.
