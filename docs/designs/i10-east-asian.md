# I10 Chinese, Japanese, Korean, Thai and Vietnamese

[Issue 301](https://github.com/occupysaas/gidora/issues/301)

## Decisions

- **Simplified Chinese** comes first, for readers in mainland China. Browsers that
  ask for Traditional Chinese get their next language first, as
  [I6](i6-many-languages.md) decided. A Traditional catalog can be added later.
- **Address.** Business software in these languages is polite and mostly leaves
  out the word for "you". The word lists give the details:
  [Chinese](../translations/zh-CN.md), [Japanese](../translations/ja.md),
  [Korean](../translations/ko.md), [Thai](../translations/th.md) and
  [Vietnamese](../translations/vi.md).
- **Counts** have one form.
- **Forbidden words** in Chinese, Japanese and Thai must match inside a sentence,
  because these languages put no spaces between words. Their rules allow letters
  on both sides.
- **Thai** ends sentences without a mark.

Translation, review and checks work as in [I7](i7-romance-dutch.md).
