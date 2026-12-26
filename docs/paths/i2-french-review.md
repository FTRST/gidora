# I2: French translation review

Issue: [#24](https://github.com/occupysaas/gidora/issues/24)

- **Track:** I, Languages and accessibility
- **Size:** Small
- **Needs:** [C5](c5-app-shell.md)
- **Notes:** independent

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- One AI model reviews every `fr` message in its interface context and
  checks the meaning by translating it back into English. A model from
  another company then checks the work.
- Check punctuation spacing and accents on capitals.
- A short word list, so later translations stay consistent.

## Out of scope

- Adding other languages.
- Copying wording from Jira's own translations.

## Code areas

- the `fr` message catalog

## Decision

- Use formal address (vous).

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Read the design in `docs/designs/i2-french-review.md`.
3. Work on a branch named `i2-french-review`. The pull request says `Closes #24`.
