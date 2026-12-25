# Gidora

Gidora is an open-source, clean-room issue tracker that aims to work with
clients written for the Jira Cloud REST API. It is licensed
[Apache-2.0](LICENSE).

Gidora is not affiliated with, endorsed by, or derived from Atlassian.

## Status

Only an empty shell runs so far. The first goal is 0.1.0, an early preview made for feedback
on the user interface. The [roadmap](docs/paths/README.md) lists the work and
who can take it.

## Built with

Go and PostgreSQL on the server; Vue, TypeScript, Pinia and Tailwind in the
browser. The interface starts in English, German, French, Brazilian Portuguese
and Hebrew.

## Run it from source

You need Go 1.27 and Node 22.12 or later.

```bash
(cd web && npm ci && npm run build)
go run ./cmd/gidora
```

Then open <http://127.0.0.1:8080>. Set `GIDORA_ADDR` to use another address.
For live reload, also run `npm run dev` in `web/`.

## Taking part

Read [CONTRIBUTING.md](CONTRIBUTING.md) and [CLEAN_ROOM.md](CLEAN_ROOM.md)
first. Report security problems as described in [SECURITY.md](SECURITY.md).
