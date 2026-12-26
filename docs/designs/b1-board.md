# B1: Board

Issue: [#10](https://github.com/occupysaas/gidora/issues/10)

## Decisions

**One Kanban board per project.** Its ID is an identity column on the project.
PostgreSQL fills it for existing projects and on each insert. The board shares
the project's name and visibility.

**One column per status**, in order: To Do, In Progress, Done. Each issue is a
link. On phones, buttons switch between columns.

**Cards follow issue number.** The next page starts after the last number
returned, so deleting an earlier issue can't make the reader skip one. The web
app stops at 1,000 cards and counts only the cards shown.

**The address keeps the project key.** Without one, use the last project from
the create form or board, then the first visible project by name.

## Left for later

- Moving and ranking cards: B2.
- Filtering with JQL: Q2.
