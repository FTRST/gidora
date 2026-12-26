# W8 Limits and storage for files

[Issue 160](https://github.com/occupysaas/gidora/issues/160)

## Why

Files fill a server without anyone seeing which project did it. A database that
holds many large files is also slow to copy and to restore.

## Decisions

### A limit for each project

- **Server administrators set it**, in MiB, because they pay for the space. One
  number is the default for projects without their own. At first there is none.
- **What counts** is the size of every complete file on the project's issues, also
  while the project is in the trash. Previews and unfinished uploads don't count.
- **It is checked twice.** Before an upload begins, so that nobody sends a large
  file to a full project. Then in the transaction that shows the files, with the
  project locked, so that two uploads at once can't both pass. A request that
  doesn't fit gets 413 and none of its files are kept. The Jira import skips such
  files and reports them, as it does with files that are too large.
- Lowering a limit below what is used deletes nothing. It stops new files.
- **The sizes are added up when they are needed**: for the page, and at an upload
  when a limit applies. A stored total would have to follow every deleted issue
  and project, which delete their files inside the database.

### Storage outside the database

- **One object for each file**, under a random name, and never changed after
  that. Tools that copy or expire objects then see whole files, and a later item
  can send people straight to storage. One object for each piece would rule
  that out.
- **Uploads still arrive in the database**, exactly as today, and the files are
  visible at once. The server then moves each complete file to storage, checks
  that it arrived, and deletes its pieces. Existing files move the same way,
  oldest first, so turning storage on is all it takes. Adding files keeps working
  while storage is slow or down, storage never holds half a file, and the upload
  and import code stay as they are. The cost: each new file passes through the
  database once, and so through its write-ahead log. Sending uploads straight to
  storage would need multipart uploads there, and a way to clean up the ones that
  stop.
- **Reading:** the file's row says where it is. From storage the server streams
  it and passes ranges on. The permission is checked in the database as before,
  each time a range is fetched. A download that began before a file moved goes on
  from storage.
- **Deleting never calls storage inside a request.** A table lists every object
  and the file that uses it. When that file goes, with its issue or project too,
  the object is left without one, and the server deletes it 7 days later.
  `GIDORA_S3_KEEP_DAYS` changes that. An object whose move stopped halfway goes
  the same way.
- Several servers can share the work. Each file is moved by one of them.
- Previews stay in the database. They are small.
- **Settings:** `GIDORA_S3_URL` is the address of the bucket, in either style.
  `GIDORA_S3_REGION`, `GIDORA_S3_ACCESS_KEY` and `GIDORA_S3_SECRET_KEY` go with
  it. Without them nothing changes. If the database names files in storage and
  the settings are missing, the server says so and doesn't start.

### No client library

- Gidora needs four requests: store, read with a range, delete, and ask whether
  an object exists. They are written on `net/http` and signed with AWS Signature
  Version 4, as mail is written on `net/smtp`.
- `aws-sdk-go-v2/service/s3` would add 10 modules and `minio-go` 14 direct ones.
  Both are Apache-2.0. Gidora has six direct dependencies.
- **Source:** AWS's public documentation of the Amazon S3 REST API and of
  Signature Version 4. CLEAN_ROOM.md lists sources for Jira only, so this one
  needs the maintainer's agreement.

### Backups

- **A backup is a copy of the database and the bucket. Copy the database first.**
- Objects never change, and one stays for 7 days after its file is deleted. So
  the bucket, or a copy of it made after the database copy, holds every file that
  a database copy of the last 7 days names.
- `gidora check-files` asks storage for every object that the database names, and
  lists the ones that are missing. Run it after restoring a copy.
- After an older copy is restored, files that were added later stay in the bucket
  and Gidora doesn't know them.

## What changes

One migration. In `internal/attachments`: the limit, reading from storage, and
the work that moves and deletes. A small package for the four requests.
`cmd/gidora` gets the settings and `check-files`. Four operations of our own, for
the limits and what each project uses. A page for server administrators, and the
usage on the project's page. The README says how to set it up and back it up.

## Tests

Check the signature against the examples in AWS's documentation. A made-up
storage service in the repository, like the ones for mail and Jira, checks every
signature and can fail on request. With it: moving, also while someone downloads
and when storage fails halfway; ranges; a hidden issue; deleting a file, an issue
and a project, before and after the 7 days; two servers; the missing settings.
For the limit: at it, over it, two uploads at once, the trash, a lowered limit,
and an import that doesn't fit.

## Left for later

Moving files back into the database. Sending people straight to storage. Uploads
that don't pass the database. A limit for one person or for the whole server.
