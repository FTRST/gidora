import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import languages from '../src/locales/languages.json' with { type: 'json' }
import { checkPage, open } from './helpers'

for (const [code, theme, label] of [['en', 'dark', 'Language'], ['de', 'light', 'Sprache'], ['he', 'light', 'שפה']] as const) {
  test(`language menu in ${code} fits and loads one catalog`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 640 })
    const catalogs: string[] = []
    page.on('request', (request) => {
      const match = new URL(request.url()).pathname.match(/\/([a-z]{2}(?:-[A-Z]{2})?)(?:\.json|-[\w-]+\.js)$/)
      if (match && languages.some(l => l.code === match[1])) catalogs.push(match[1]!)
    })
    await open(page, '/', code, theme)
    expect(catalogs).toEqual([code])
    await page.getByRole('button', { name: label, exact: true }).click()
    const options = page.getByRole('menuitemradio')
    const names = languages.map(l => l.name).sort(new Intl.Collator(code).compare)
    await expect(options).toHaveText(names)
    await page.keyboard.press('End')
    await expect(page.getByRole('menuitemradio').last()).toBeFocused()
    await page.keyboard.type('por')
    await expect(page.getByRole('menuitemradio', { name: 'Português' })).toBeFocused()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}

test('failed switch leaves Hebrew and its direction in place', async ({ page }) => {
  await open(page, '/', 'he')
  await page.route(/\/de(?:\.json|-[\w-]+\.js)/, (route) => route.abort())
  await page.getByRole('button', { name: 'שפה', exact: true }).click()
  await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
  await expect(page.getByRole('alert')).toContainText('שפה')
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  expect(await page.evaluate(() => localStorage.getItem('gidora.locale'))).toBe('he')
})

test('a failed initial catalog shows the error in English without losing the saved choice', async ({ page }) => {
  await page.route(/\/he(?:\.json|-[\w-]+\.js)/, (route) => route.abort())
  await open(page, '/', 'he')
  await expect(page.getByRole('alert')).toContainText('Couldn’t load that language')
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  await expect(page.locator('html')).toHaveAttribute('dir', 'ltr')
  expect(await page.evaluate(() => localStorage.getItem('gidora.locale'))).toBe('he')
})

test('permission names work on a direct visit without the English catalog', async ({ page }) => {
  await open(page, '/people/permissions/1', 'de')
  await expect(page.getByText('Projekte ansehen', { exact: true })).toBeVisible()
})

// Languages that must be complete are checked on every page elsewhere.
for (const { code } of languages.filter((language) => !language.required)) {
  test(`pages fit a narrow screen in ${code}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 640 })
    for (const path of ['/projects', '/board', '/browse/DEMO-1', '/search', '/account', '/people', '/people/notifications', '/fields']) {
      await open(page, path, code)
      await expect(page.locator('html')).toHaveAttribute('lang', code)
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), path).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
  })
}
