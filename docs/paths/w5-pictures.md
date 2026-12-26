# W5: Thumbnails, and pictures inside texts

Issue: [#157](https://github.com/occupysaas/gidora/issues/157), left open by [#9](https://github.com/occupysaas/gidora/issues/9)

- **Track:** W, Issues
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Small previews of pictures in the list of files, with the documented operation.
- Put a picture into a description or comment by pasting, dropping or choosing it, with a text for people who can't see it.
- Clients that read the text get the documented format.

## Out of scope

- Editing pictures.
- Previews of other files.

## Code areas

- `internal/attachments`
- `web/src/richtext`, `web/src/issues`

## Decisions needed

- How to make previews safely from files that people upload, without a new dependency if possible.
- What happens to a text when its picture is deleted.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/w5-pictures.md`.
3. Work on a branch named `w5-pictures`. The pull request says `Closes #157`.
