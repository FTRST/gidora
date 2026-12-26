# N4 Mentions

[Issue 87](https://github.com/occupysaas/gidora/issues/87) · [Plan](../superpowers/plans/2026-12-26-mentions.md)

## Why

People want to bring someone into an issue while they write, without having to
know their exact name or tell them somewhere else.

## Decisions

- Save the documented `mention` node with the account ID and the name at that
  time. Other clients can read it, and a new name doesn't change old text.
- The web app asks for the current names of all mentioned people in one
  request. Someone the reader can't see keeps the saved name. Rewriting texts
  in the server would touch every place that returns one, and could give away
  names.
- A mention of someone who can't see the issue is saved as it is. Nobody is
  told and nothing is refused, so imported texts keep working. The list offers
  only people who can see the issue, and says when nobody matches. Getting
  access later doesn't send old mentions.
- Only a mention that the text didn't have before counts. Someone who heard
  about a comment and is then mentioned in an edit of it gets that same
  notification again, once, as a mention.
- An assignment says more than a mention, and a mention more than a status
  change or comment. Each person gets one notification per change.
- Mentioned people start watching under the rules of [N1](n1-watching.md).
  Those who stopped watching get the notification but stay off the list.
- The focus stays in the text while the list is open. Arrow keys choose,
  Enter and Tab insert, Escape closes. A button in the toolbar types the `@`,
  because it's hard to find on some phone keyboards.
- Text fields that administrators add have no mentions. The brief covers
  descriptions and comments.

## What changes

Two operations from the platform API: `user/viewissue/search` and `user/bulk`.
The notification kind `mention` needs a migration. The editor learns a `mention`
node. Texts that already had one can now be edited around it as before.

## Tests

Check new and repeated mentions, edits, people without access, assignments in
the same change, who the search offers, keys, screen reader attributes and
narrow screens in both directions.

## Left for later

Groups, and mentions in fields that administrators add.
