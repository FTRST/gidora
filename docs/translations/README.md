# Translations

Read each message where the interface uses it. Write original text, never wording
from Jira's own translations. Each language has a word list in this folder, named
by its code, such as [German](de.md). It gives the agreed word for each term and
how to address people. Run `npm run check:locales` in `web/`.

No person who speaks these languages has reviewed the texts yet. Until someone
can, two AI models from different companies work on them. Claude Opus writes new
translations. Codex then verifies each message in context: it translates it back
without consulting the English and compares the meanings. Corrections from people
who speak a language are very welcome and win over both.

`npm run check:locales` also checks what a program can: the agreed word for each term,
informal address, numbers, names, quotation marks, and that the same English is translated
the same way. When a button has a longer name for screen readers, that name must contain the
words on the button, so that people can use it by voice. The rules and their exceptions are in
[`translation-rules.json`](../../web/scripts/translation-rules.json). When you change a word
list, change them too. When a review finds a mistake that could come back, add a rule.
These checks only know past mistakes. They can't say whether a sentence is right.

## Adding a language

Work in `web/`. Add a row to `src/locales/languages.json` with the tag,
the language’s own name, `ltr` or `rtl` and `"required": false`. Use a two-letter
code with an optional region, such as `zh-CN`. Add the matching JSON catalog
and a word list here. Put machine-checkable terms, forbidden words, shared
English words and any special quotation pair in `scripts/translation-rules.json`.
No application or server changes are needed.

Keep keys sorted. Keep each complete thought together, including names and
counts. When the same word is a command in one place and a state in another,
give each its own key. Explain ambiguous words in `src/locales/notes.json`.
Say where the text appears, what each placeholder means and any length limit.
The checker requires notes for short phrases containing words in `ambiguous`.

English, German, French, Brazilian Portuguese and Hebrew must be complete.
For other languages omit untranslated keys. The app, emails and device alerts
use English for them. A change to English leaves the translation visible but
marks it for review. Each reviewed key has a short digest of its English in
`src/locales/source/<code>.json`. Commit this generated file with the catalog.

- Run `npm run missing -- pl` to see missing and outdated messages with notes.
- Run `npm run check:locales` to check every catalog.
- After reviewing individual translations run `npm run reviewed -- pl key1 key2`.
  Use `npm run reviewed -- pl --all` only after reviewing every entry.

## Whole counts

When English has pipes, write a complete message for each form, separated by
` | `. Repeat all placeholders in each form. Japanese has one form without a
pipe. Use the distinct cardinal forms encountered at 1, 2, 3, 5, 0, 11 and
100, in that order. German has one and other. Polish and Ukrainian have one,
few and many. Slovenian has one, two, few and other. Hebrew has one, two and
other. Use ordinary plurals for millions in Romance languages.

In Vue pass the unformatted count as the third argument and display the
formatted number, as in `t('progress.lastDays', { count: n(days) }, days)`.
For a limit use the limit to choose the form. In Go supply the decimal count
as `Values["count"]` on a mail phrase.

## Fonts

Both shipped Glacial Indifference weights cover Czech, Polish, Romanian,
Turkish, Hungarian and Croatian letters. They lack Vietnamese letters such
as ơ and ư. Vietnamese uses the system font throughout, as do Hebrew, Greek,
Cyrillic, Devanagari and Thai. Simplified Chinese, Japanese and Korean prefer
installed fonts for each writing system, then the system font. No extra
fonts are downloaded. Check the menu and long words at 320 pixels.
