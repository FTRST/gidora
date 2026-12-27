import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'
import en from '../src/locales/en.json' with { type: 'json' }
import de from '../src/locales/de.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }

for (const [locale, theme, messages] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test('program webhook counts fit in ' + locale, async ({ page }) => {
    await answerWith(page, createMockServer())
    await page.setViewportSize({ width: 320, height: 700 })
    for (const path of ['/people/programs', '/account']) {
      await open(page, path, locale, theme)
      await expect(page.getByText(messages['oauth.webhooks'].replace('{total}', '2'), { exact: true })).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}
