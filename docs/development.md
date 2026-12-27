# Commits, builds and deployments on issues

A code host or build server can send what it did for an issue. The issue page then
shows pull requests, branches, commits, the last build of each pipeline and the
last deployment to each environment, with links to them. Gidora never contacts
the other system.

> **Everyone who can see the issue sees what was sent**, also when it comes from a private
> repository. Send titles and names that all of them may read. Gidora doesn't keep email addresses.

## Set it up

1. A server administrator registers a program as in [Connect a program](oauth.md) and allows
   **Send development information** (`send:gidora-development`) and `offline_access`.
2. A person opens the program's address for signing in and agrees. The program can link
   only issues that this person can see. An account made for this purpose is a good choice.
3. The program keeps the refresh token.

A personal access token doesn't work here: the data belongs to a program. It can read and delete only
what it sent itself. If the person takes the access back, or the program is turned off, what it sent stays.
Deleting the program deletes it too.

## Keep the token

An access token lasts an hour. Each renewal gives a new refresh token, and the old one ends. So the
place that renews must be able to save the new one, and only one renewal may run at a time.

**Secrets of a CI job usually can't be changed by the job.** So don't put the refresh token there. Keep it on a machine
of your own, such as a self-hosted runner, and let jobs on it use this script. It needs `curl`, `jq` and `flock`.

```sh
#!/bin/sh
# gidora-token: prints an access token. The directory must belong to the runner only (chmod 700).
set -eu
site=https://tracker.example.org
client=example-program
cd /var/lib/gidora-token
umask 077
exec 9> lock
flock 9
if [ -z "$(find access -mmin -50 2>/dev/null)" ]; then
  curl -fsS "$site/oauth/token" -d grant_type=refresh_token -d client_id="$client" \
    --data-urlencode refresh_token@refresh > reply
  jq -ej .refresh_token reply > refresh.new
  jq -ej .access_token reply > access.new
  mv refresh.new refresh
  mv access.new access
  rm reply
fi
cat access
```

Write the first refresh token to the file `refresh`, without a line break at the end (`printf %s`). Every job that
runs on this machine can use the token, so don't run code of strangers there. If a reply gets lost, a person has
to agree again.

## Send a build

A step at the end of a job. `$BRANCH`, `$RUN` and `$RUN_URL` stand for the values of your CI.

```sh
keys=$(printf %s "$BRANCH" | grep -oE '[A-Z][A-Z0-9_]+-[0-9]+' | sort -u | jq -Rn '[inputs]')
[ "$keys" = '[]' ] && exit 0
jq -n --argjson keys "$keys" --argjson run "$RUN" --arg url "$RUN_URL" '{builds: [{
  pipelineId: "main", displayName: "Tests", buildNumber: $run, updateSequenceNumber: (now * 1000 | floor),
  state: "successful", lastUpdated: (now | todate), url: $url, issueKeys: $keys }]}' |
  curl -fsS https://tracker.example.org/rest/builds/0.1/bulk -H "Authorization: Bearer $(gidora-token)" \
    -H 'Content-Type: application/json' --data-binary @-
```

The answer lists the build under `acceptedBuilds` or, with a reason, under `rejectedBuilds`. It **doesn't say whether an issue
exists** or whether the person can see it.

- `updateSequenceNumber` decides which update is newer. An older one never replaces a newer one, and sending the same
  again changes nothing.
- States are `pending`, `in_progress`, `successful`, `failed`, `cancelled` and `unknown`. Deployments also have `rolled_back`.
- Issues are linked only by the keys or IDs in `issueKeys` and `associations`, not by what a title or message mentions.

| To send | Use |
|---|---|
| Builds | `POST /rest/builds/0.1/bulk` |
| Deployments | `POST /rest/deployments/0.1/bulk` |
| Commits, branches and pull requests | `POST /rest/devinfo/0.10/bulk` |

The published descriptions of these operations apply. The [list of limits](designs/a26-development-info.md) is in the design.
Gidora keeps the newest 10,000 entries of each program.
Nothing reacts to this data: no notifications, rules or webhooks, and the search doesn't find it.
