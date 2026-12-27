# Contributing to Gidora

## Before you start

1. Read [CLEAN_ROOM.md](CLEAN_ROOM.md). Every contribution must follow it.
2. Pick a free item from the [roadmap](docs/paths/README.md) and comment
   `claiming` on its issue. Wait for the maintainer to add `claimed`.
3. For a bug, comment on its issue. For anything else substantial, open an
   issue first.

## Rules

- **One roadmap item or one bug per pull request.**
- **Tests are required.** New behavior comes with a test that fails without it.
- **Tests run in GitHub Actions, not on your computer.** Open a draft pull
  request to run them. Formatting, type checks and builds are fine locally.
- **Every test job finishes within 15 minutes.** Aim for 10. Split a job that
  grows past that; never drop a test to save time.
- **No test may fail because a machine was slow.** Wait for an event, not for a
  fixed time.
- **Checks of speed are optional.** Times depend on the computer, and shared
  ones are never steady. So nothing that measures time runs for each pull
  request, for a release or on a schedule. Start it by hand and compare on the
  same computer: `go run ./scripts/large`, or the workflow `large`. A required
  test may have a generous time limit only to end one that hangs.
- **All interface text is translatable** and present in every required language.
  Layouts work right to left. Follow the [translation guide](docs/translations/README.md).
- **Interface work follows [docs/ui-ux.md](docs/ui-ux.md).** Form rows use the
  shared `FormRow`, so inputs and buttons line up.
- **Dependencies** follow the licence rules in
  [CLEAN_ROOM.md](CLEAN_ROOM.md#dependencies).
- **No secrets or real data** in code, issues or logs. Write every ticket as if
  it were public.

## Changing the API contract

`api/openapi.json` lists every operation Gidora plans to support. It is
generated, so don't edit it. To add an operation:

1. Add its name to `api/operations.json`, under the roadmap item that needs it.
   Deprecated operations are refused.
2. Download the two descriptions named in [NOTICE](NOTICE), then run
   `node api/extract.mjs <platform.json> <software.json>`. If that also changes
   other operations, say so in the pull request.
   For something the published API doesn't cover, add an operation under
   `/rest/gidora/1/` to `paths` in `api/overlay.json` instead.
3. Run `cd api && npm ci && npm run generate` for the Go and TypeScript types.
4. Add a handler in `web/mock/handlers.ts` and an example request in
   `web/mock/server.test.ts`. Type checking fails until both exist.

## Changing the database

Add a file to `internal/store/migrations/` with the next number. Never edit one
that has been merged: databases that already ran it won't run it again. There
are no down migrations.

Any query that returns something from a project must limit it to
`visible_projects`, so that nothing leaks between projects. Test it with someone
who isn't a member.

## Working on the interface without a server

Run `npm run dev:mock` in `web/`. It serves the whole contract from made-up
data in `web/mock/data.ts`, kept in memory until you restart it. Call it with
the typed client in `web/src/api/client.ts`.

## Working on an item

1. Read its brief in [docs/paths](docs/paths/README.md).
2. Write a short design in `docs/designs/` that settles the brief's open
   decisions, and get the maintainer's agreement before building.
3. Work on a branch in your fork, named after the brief.
4. Open a pull request that says `Closes #<issue>` and fill in the template.

## Licence and sign-off

Gidora is licensed under the [Apache License 2.0](LICENSE), and contributions
are accepted under the same terms. Sign off every commit with `git commit -s`
to certify the
[Developer Certificate of Origin 1.1](https://developercertificate.org/).
