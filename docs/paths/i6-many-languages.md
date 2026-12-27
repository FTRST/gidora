# I6: Get ready for many languages

Issue: [#297](https://github.com/occupysaas/gidora/issues/297), part of [#43](https://github.com/occupysaas/gidora/issues/43)

- **Track:** I, Languages and accessibility
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The browser loads only the language it shows.
- Plurals for languages with more than two forms, and fonts for every script.
- Clear up English texts that can be read in two ways, and note where each short text is used. Translators and checks see the notes.
- The checks for wording work for any language with a word list.

## Out of scope

- The translations themselves.

## Code areas

- `web/src/i18n.ts`
- `web/scripts`
- `docs/translations`

## Decisions needed

- What a language shows for a text that is not translated yet, so that contributors need not write 31 languages.
- How large the program may grow.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/i6-many-languages.md`.
3. Work on a branch named `i6-many-languages`. The pull request says `Closes #297`.
