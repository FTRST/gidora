# W4 Attachments

[Issue 9](https://github.com/occupysaas/gidora/issues/9) · [Plan](../superpowers/plans/2026-12-26-attachments.md)

## Why

A screenshot or a log often explains a problem better than words.

## Decisions

- **Files are stored in PostgreSQL**, in pieces of 512 KiB. A backup of the database
  is then complete, deleting an issue deletes its files, several servers can share
  them, and there is no folder to mount and protect. A folder or object storage
  would keep the database smaller. The limits here are low enough to begin without
  them, and the pieces could move there later.
- **A file can have up to 25 MiB.** `GIDORA_ATTACHMENT_MB` changes that, up to 1024,
  and 0 turns uploads off. One request can bring 20 files.
- **Pieces are written as they arrive**, outside a transaction, so that slow uploads
  hold neither memory, nor a database connection, nor a lock on the issue. The
  files stay invisible until all of them are complete. Then one short transaction
  checks the permission again, shows them and writes the history. Leftovers of a
  stopped server go away with later uploads.
- **Only PNG, JPEG, GIF and WebP images open in the browser**, and only if their
  content says that they are one. Everything else, SVG and PDF too, is a download
  without a type. Every answer also forbids scripts. Otherwise a file could act in
  the name of the person who opens it. The API still names the type that the
  sender gave.
- **Names** lose folders, control characters and marks that change the direction of
  text, which can disguise an extension. Two files can have the same name.
- **Permissions:** the documented ones to add files, delete one's own and delete any.
  The upgrade gives them to the roles that can do the same with comments.
- Adding and deleting appear in the history. They notify nobody.
- Content is sent directly, without the documented redirect. Clients that follow
  redirects see no difference. Gidora doesn't ask for the `X-Atlassian-Token` header,
  because it already refuses changes from other sites.

## What changes

Two tables, the package `internal/attachments`, the documented operations except
thumbnails, the `attachment` field, and a section on the issue page.

## Tests

Check privacy, permissions, sizes above one piece, ranges, the limit, unfinished
uploads, risky types and names, and that deleting an issue leaves nothing behind.

## Left for later

Thumbnails, pictures inside texts, files while creating an issue, searching by
attachments, a limit for a whole project, and storage outside the database.
