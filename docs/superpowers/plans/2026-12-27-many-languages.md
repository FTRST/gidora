# Many languages implementation plan

[Design](../../designs/i6-many-languages.md)

- [x] Add cases in web/src/stores/locale.test.ts, web/scripts/checks.test.mjs,
  internal/mail/text_test.go and web/e2e/languages.spec.ts. Assert preference
  order, integer forms, optional gaps, stale notes, failed downloads and widths.
- [x] Read web/src/locales/languages.json in web/src/i18n.ts, web/mock/handlers.ts,
  web/mock/peopleOperations.ts and internal/mail/text.go. Test Known and Phrase
  against missing keys and synthetic catalogs. Measure two Go builds.
- [x] Await language loading in web/src/main.ts and web/src/stores/locale.ts.
  Update web/src/App.vue, web/src/ui/ChoiceMenu.vue and web/src/style.css.
- [x] Review web/src/locales/en.json and all four translations. Add notes.json.
  Check forms and English digests in web/scripts/check-locales.mjs.
  Document the missing message command in docs/translations/README.md.
- [x] Run formatting, vet, type, UI, catalog and build checks. Review the diff.

## Review Focus

- A slow first selection after a second one, blocked storage, unknown tags.
- Traditional Chinese before a supported alternative, Norwegian variants.
- 0, 1, 2, 5, 11, 22 and 101, formatted counts and English fallback.
- Metadata mistaken for translations, missing placeholders in one form.
- Hebrew punctuation, long names, script fallback and phone width.
