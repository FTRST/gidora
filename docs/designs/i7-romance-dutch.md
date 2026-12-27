# I7 Spanish, Catalan, Italian, Romanian and Dutch

[Issue 298](https://github.com/occupysaas/gidora/issues/298)

## Decisions

- **Formal address.** Gidora is used at work, and its other languages are formal
  too. The word lists give the details.

  | Language | Sentences | Buttons |
  |---|---|---|
  | [Spanish](../translations/es.md) | *usted*, understood in Spain and Latin America | Infinitive |
  | [Catalan](../translations/ca.md) | *vós* forms (*Trieu*) | Short command (*Desa*) |
  | [Italian](../translations/it.md) | Impersonal, without *tu* or *voi* | Short command (*Salva*) |
  | [Romanian](../translations/ro.md) | Polite plural, mostly without *dumneavoastră* | Noun (*Salvare*) |
  | [Dutch](../translations/nl.md) | *u* | Infinitive |

- **One Spanish.** It avoids words that only one region uses, such as *fichero*,
  *ordenador* and *computadora*. A regional catalog can be added later.
- **Optional catalogs.** All five are complete now, but a change to English
  doesn't wait for them. New messages appear in English until someone
  translates them, as [I6](i6-many-languages.md) describes.
- **Two models.** Claude Opus translates. Codex verifies every message by
  translating it back in context. A program checks each message in between and
  returns it with the reason if it breaks a rule.

## Rules added

- Each language has its agreed words and its forbidden words, such as informal
  address, in `translation-rules.json`.
- Thousands may be grouped with a no-break space, as Spanish does.
- Commands to type, such as `gidora allow-passwords`, must stay as they are.
- Thai doesn't end sentences with a mark. This is for I10, but the check is shared.

## Checks

- `npm run check:locales` covers every message of every language.
- The browser tests open eight pages in each optional language at 320 pixels.
  They check that nothing is wider than the screen, that controls line up and that
  axe finds nothing.
