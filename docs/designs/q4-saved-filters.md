# Q4: Saved filters

Issue: [#17](https://github.com/occupysaas/gidora/issues/17)

## Decisions

Only the owner can see or change a filter. Lock the owner's row before
counting on create. A unique index protects names even during a rename.

Check syntax on save. Resolve values only when running the search, so a
deleted project can't stop the owner from managing a filter.

Keep the filter ID in the address. Add JQL while trying changes. Updating
the filter or saving a copy leaves just the ID.

## Left for later

- Sharing, subscriptions, board filters and referring to a filter in JQL.
