import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'

test('switches language and keeps it after a reload', async ({ page }) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Gidora' })).toBeVisible()

  await page.getByLabel('Language').selectOption('de')
  await expect(page.getByLabel('Sprache')).toHaveValue('de')

  await page.reload()
  await expect(page.getByLabel('Sprache')).toHaveValue('de')
})

for (const [code, dir] of [['en', 'ltr'], ['de', 'ltr'], ['he', 'rtl']] as const) {
  test(`${code}: fits the window and passes accessibility checks`, async ({ page }) => {
    await page.addInitScript((c) => localStorage.setItem('gidora.locale', c), code)
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('lang', code)
    await expect(page.locator('html')).toHaveAttribute('dir', dir)

    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)
    expect(overflow).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
