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
- **All interface text is translatable** and present in every language.
  Layouts work right to left.
- **Form rows use the shared form row component**, so inputs and buttons line
  up. Don't align them by hand.
- **Dependencies** follow the licence rules in
  [CLEAN_ROOM.md](CLEAN_ROOM.md#dependencies).
- **No secrets or real data** in code, issues or logs. Write every ticket as if
  it were public.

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
