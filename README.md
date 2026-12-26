# Gidora

Gidora is an open-source, clean-room issue tracker that aims to work with
clients written for the Jira Cloud REST API. It is licensed
[Apache-2.0](LICENSE).

Gidora is not affiliated with, endorsed by, or derived from Atlassian.

## Status

0.1.0 is an early preview, made for
[feedback on the interface](https://github.com/occupysaas/gidora/issues/new?template=interface-feedback.yml).
It has projects, issues, comments, a board, a backlog and search. **Don't use it
for sensitive data or expose it to the internet.** The
[known gaps](docs/known-gaps.md) say what is missing, and the
[roadmap](docs/paths/README.md) who can build it.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/board-dark.png">
  <img src="docs/images/board-light.png" alt="The board of a bike shop's project, with cards in the columns To Do, In Progress and Done">
</picture>

<details>
<summary>More screenshots</summary>

![An issue with formatted text, comments and its details at the side](docs/images/issue.png)
![Search results in a table, with controls for project, type, status and person](docs/images/search.png)
![The backlog of a library's project in Hebrew, laid out from right to left](docs/images/backlog-hebrew.png)

</details>

## Built with

Go and PostgreSQL on the server; Vue, TypeScript, Pinia and Tailwind in the
browser. The interface starts in English, German, French, Brazilian Portuguese
and Hebrew.

## Try it

You need Docker with Compose, or Podman with `docker compose` and its socket
running (`systemctl --user start podman.socket`). In a copy of this repository,
start Gidora and its database:

```bash
docker compose up -d --build
```

Then load the demo, with made-up people, projects and issues in five languages.
It prints how to sign in:

```bash
docker compose run --rm gidora demo
```

Or start empty, with an account of your own. This asks for a password:

```bash
docker compose run --rm gidora add-user -email you@example.com -name "Your name" -admin
```

Then open <http://127.0.0.1:8080>. Only your computer can reach it. If the port is
taken, put another one in front, as in `GIDORA_PORT=9000 docker compose up -d`.

- `docker compose run --rm gidora demo -reset` starts the demo over, with a new
  password. It deletes accounts, projects and their contents, including your
  changes. Roles, statuses, workflows and fields survive. It refuses if the database has accounts
  other than the demo's.
- `docker compose down` stops everything and keeps the data.
  `docker compose down -v` deletes the data too.

## Run it from source

You need Go 1.27, Node 22.12 or later, and PostgreSQL 18. This starts a database
for trying things out:

```bash
docker run -d --name gidora-db -p 127.0.0.1:5432:5432 \
  -e POSTGRES_USER=gidora -e POSTGRES_PASSWORD=gidora docker.io/library/postgres:18
export GIDORA_DATABASE_URL=postgres://gidora:gidora@localhost:5432/gidora
```

Build the web app, add yourself as an administrator, and start the server:

```bash
(cd web && npm ci && npm run build)
go run ./cmd/gidora add-user -email you@example.com -name "Your name" -admin
go run ./cmd/gidora
```

Then open <http://127.0.0.1:8080>. For live reload, also run `npm run dev` in
`web/`. `go run ./cmd/gidora help` lists the settings.

## Sign in with an OpenID Connect provider

Set `GIDORA_URL` to the public origin of Gidora, without a path or trailing
slash. Register `{GIDORA_URL}/rest/gidora/1/oidc/callback` as the exact redirect
URI for the authorization code flow with PKCE.

Set `GIDORA_OIDC_ISSUER` to the issuer URL and `GIDORA_OIDC_CLIENT_ID` to the
registered client ID. Set `GIDORA_OIDC_CLIENT_SECRET` for a confidential client.
Leave it empty for a public client. `GIDORA_OIDC_NAME` sets the name on the
button and defaults to “single sign-on”. Restart Gidora.

Use a provider you trust to verify email addresses. The first sign-in links
an existing active account by verified address. Removing a link allows that
match again. Signing out ends the session in Gidora only.

## Taking part

Read [CONTRIBUTING.md](CONTRIBUTING.md) and [CLEAN_ROOM.md](CLEAN_ROOM.md)
first. Report security problems as described in [SECURITY.md](SECURITY.md).
