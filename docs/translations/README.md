# Translations

Read each message where the interface uses it. Write original text with
formal address in [German](de.md), [French](fr.md), [Brazilian Portuguese](pt-BR.md)
and [Hebrew](he.md). Run `npm run check:locales` in `web/`.

No person who speaks these languages has reviewed the texts yet. Until someone
can, two AI models from different companies do it. The first reviews each
message in context, translates it back without consulting the English and
compares the meanings. The second reviews the result. Corrections from people
who speak a language are very welcome and win over both.

`npm run check:locales` also checks what a program can: the agreed word for each term,
informal address, numbers, names, quotation marks, and that the same English is translated
the same way. The rules and their exceptions are in
[`translation-rules.json`](../../web/scripts/translation-rules.json). When you change a word
list, change them too. When a review finds a mistake that could come back, add a rule.
These checks only know past mistakes. They can't say whether a sentence is right.
