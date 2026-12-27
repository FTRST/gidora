# I6 Get ready for many languages

[Issue 297](https://github.com/occupysaas/gidora/issues/297) · [Plan](../superpowers/plans/2026-12-27-many-languages.md)

## Why

Shipping every message to every browser gets expensive at 31 languages.
Requiring every contributor to speak them all would stop small changes.

## Decisions

- Keep one JSON list with tag, own name, direction and whether a catalog must
  be complete. The database already accepts text. Keep the keyboard menu,
  sort names in the displayed language and let the list scroll.
- Try each requested tag exactly and then by base. Accept no and nn for nb.
  Use zh-CN for Simplified Chinese. Defer that match for Taiwan, Hong Kong
  and traditional script until all other requests fail.
- Wait for a hashed catalog before mounting or changing text and direction.
  Only the latest choice may win. On failure keep the current language and
  report the error. At startup try English if the first choice fails.
- Require en, de, fr, pt-BR and he in full. Load English alongside an optional
  language so missing messages can use English grammar. Keep showing reviewed
  translations when English changes and report stale keys by a saved digest.
  Keep the server self-contained even at the cost of a larger executable.
- Use vue-i18n pipes for whole counts. Order distinct cardinal categories by
  their first occurrence at 1, 2, 3, 5, 0, 11 and 100. These cover the planned
  languages. Use the ordinary plural for exact millions in Romance languages
  and for Hebrew multiples of ten across versions of CLDR. Fractions need
  separate rules if a future message calls for them.
- Keep protocol values and server uniqueness checks independent of display
  language. Use the reader's language for sorting and filtering display text.
  Use local fonts where Glacial lacks letters. Headings keep their
  capitals, which browsers form by language. Scripts without capitals get no
  extra space between letters. Typing letters in a menu moves to a name.
- Keep translator notes outside the app. Separate actions from states and
  give translators complete phrases so they can change word order.

## What changes

The web app, mock, mail and push use the list. Checks validate each plural
form and the notes, and report missing and outdated work. See the
[translation guide](../translations/README.md) for the workflow and fonts.

## Program size

With the web app built and embedded, a local Go build was 37,329,718 bytes
for five languages and 45,431,678 for 31. The extra 7.7 MiB includes both
the browser chunks and the server catalogs. For the estimate I cycled through
copies of the five catalogs, giving each copy a distinct language label to
avoid deduplication. I removed the copies and rebuilt. Actual sizes will
depend on the translations.

## Tests

Exercise preference order, failed switches, keyboard use, narrow screens,
optional catalogs, notes, plural selection and English fallback in CI.

## Left for later

I7 through I11 add catalogs and word lists. Native speakers should check
wording, typography and line breaks on their own devices.
