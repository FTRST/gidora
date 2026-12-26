# Gidora

Gidora is an open-source, clean-room issue tracker that aims to work with
clients written for the Jira Cloud REST API. It is licensed
[Apache-2.0](LICENSE).

Gidora is not affiliated with, endorsed by, or derived from Atlassian.

## Status

You can sign in, and the API can manage projects and issues. Most pages are
still to come. The first goal is 0.1.0, an early preview made for feedback on
the user interface. The [roadmap](docs/paths/README.md) lists the work and who
can take it.

## Built with

Go and PostgreSQL on the server; Vue, TypeScript, Pinia and Tailwind in the
browser. The interface starts in English, German, French, Brazilian Portuguese
and Hebrew.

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

## Taking part

Read [CONTRIBUTING.md](CONTRIBUTING.md) and [CLEAN_ROOM.md](CLEAN_ROOM.md)
first. Report security problems as described in [SECURITY.md](SECURITY.md).
