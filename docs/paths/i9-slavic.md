# I9: Bulgarian, Croatian, Czech, Polish, Slovak, Slovenian and Ukrainian

Issue: [#300](https://github.com/occupysaas/gidora/issues/300), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** I, Languages and accessibility
- **Size:** Large
- **Needs:** [I6](i6-many-languages.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Translate every message, with a word list for each language.
- Follow [the rules for translations](../translations/README.md): Codex reviews first, by translating back in context, then a model from another company. Texts that can be read in two ways are cleared up in English first.
- Dates, numbers, plurals, sorting and long words fit on a narrow screen.

## Out of scope

- Copying wording from Jira’s own translations.

## Code areas

- `web/src/locales`
- `docs/translations`

## Decisions needed

- Formal or informal address for each language.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/i9-slavic.md`.
3. Work on a branch named `i9-slavic`. The pull request says `Closes #300`.
