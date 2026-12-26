# I3: Brazilian Portuguese translation review

Issue: [#25](https://github.com/occupysaas/gidora/issues/25)

- **Track:** I, Languages and accessibility
- **Size:** Small
- **Needs:** [C5](c5-app-shell.md)
- **Notes:** independent

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- One AI model reviews every `pt-BR` message in its interface context and
  checks the meaning by translating it back into English. A model from
  another company then checks the work.
- Use Brazilian rather than European wording.
- A short word list, so later translations stay consistent.

## Out of scope

- Adding other languages.
- Copying wording from Jira's own translations.

## Code areas

- the `pt-BR` message catalog

## Decision

- Use formal address (você).

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Read the design in `docs/designs/i3-brazilian-portuguese-review.md`.
3. Work on a branch named `i3-brazilian-portuguese-review`. The pull request says `Closes #25`.
