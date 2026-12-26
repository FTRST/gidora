# W8: Limits and storage for files

Issue: [#160](https://github.com/occupysaas/gidora/issues/160), left open by [#9](https://github.com/occupysaas/gidora/issues/9)

- **Track:** W, Issues
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Administrators can limit the total size of a project's files, and see how much each project uses.
- Files can be stored in an S3-compatible service instead of the database, and existing ones can be moved there.
- Permissions, ranges and deletion work as before.

## Out of scope

- Sending people directly to the storage service.

## Code areas

- `internal/attachments`, `cmd/gidora`
- `web/src/projects`
- migrations

## Decisions needed

- Which licence-compatible client to use, if any.
- How a backup stays complete when files are elsewhere.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/w8-file-storage.md`.
3. Work on a branch named `w8-file-storage`. The pull request says `Closes #160`.
