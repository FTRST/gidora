# I4: Hebrew translation review

Issue: [#26](https://github.com/occupysaas/gidora/issues/26)

- **Track:** I, Languages and accessibility
- **Size:** Small
- **Needs:** [C5](c5-app-shell.md)
- **Notes:** independent

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- One AI model reviews every `he` message in its interface context and
  checks the meaning by translating it back into English. A model from
  another company then checks the work.
- Check right-to-left layout, icons that point a direction, and issue keys inside sentences.
- A short word list, so later translations stay consistent.

## Out of scope

- Adding other languages.
- Copying wording from Jira's own translations.

## Code areas

- the `he` message catalog

## Decision

- Use formal address (neutral wording).

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Read the design in `docs/designs/i4-hebrew-review.md`.
3. Work on a branch named `i4-hebrew-review`. The pull request says `Closes #26`.
