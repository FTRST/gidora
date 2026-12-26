# E1: Demo data and Docker Compose

Issue: [#28](https://github.com/occupysaas/gidora/issues/28)

## Decisions

**Demo data never loads by itself.** `gidora demo` loads it, and only into a
database without accounts. With Compose that is one line:
`docker compose run --rm gidora demo`. A real installation never gets made-up
accounts by accident.

**Resetting can't wipe a real installation.** `gidora demo` first writes the
email addresses of its accounts to a table, `demo_accounts`. Real databases
don't have this table, so it isn't in the migrations. `gidora demo -reset`
deletes everything and loads the demo again, but only if the table has rows and
every account in the database is in it. Someone who added their own account to a
demo deletes the database instead. What people wrote while signed in as a
demo account is deleted.

**The demo goes through the API.** Apart from the accounts, it is created by
calling the server's own handler in the same process, signed in as the made-up
people. So it follows the same rules as everything else, and changes to the
tables don't break it. The one exception is the status, until the API can change
it. Loading isn't one transaction. If it fails halfway, `-reset` repairs it.

**One password for all demo accounts.** It is random and printed once. With
`-ask-password` it is asked for, or read from standard input.

**Due dates** count from the day the demo is loaded, so some are always
overdue and some still to come.

**The database's password** is made up by a small container the first time, and
kept in a volume that only the two containers that need it can read. Trying
Gidora takes no settings, and no password that works anywhere is in the files.
The database publishes no port. Asking for a variable would be one more step for
everyone and invite weak passwords.

**Only this computer can reach Gidora.** Compose publishes it on 127.0.0.1. To
offer it to others, put a proxy with HTTPS in front and set `GIDORA_URL`.

**The image** has the program, certificates and time zones, no shell, and runs
as a user without rights. Base images are pinned by version and digest.

## Left for later

- E2: publishing the image, dependency notices in it, and building it in GitHub
  Actions. Until then no check covers `Dockerfile` and `compose.yaml`.
- B2: change the status through transitions instead of SQL.
- W3 and B1: comments and boards in the demo.
- W4: attachments need a volume, and `-reset` must delete them if they are
  files.
