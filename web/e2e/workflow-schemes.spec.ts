import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { open } from './helpers'

test('create a workflow scheme and reopen its type choices', async ({ page }) => {
  const name = crypto.randomUUID()
  await open(page, '/workflows')
  await page.getByRole('button', { name: 'Add scheme' }).press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name', { exact: true }).fill(name)
  await dialog.getByLabel('Task', { exact: true }).selectOption({ label: 'Default' })
  await dialog.getByRole('button', { name: 'Save' }).press('Enter')
  await page.getByRole('button', { name, exact: true }).press('Enter')
  await expect(dialog.getByLabel('Task', { exact: true })).toHaveValue('00000000-0000-4000-8000-000000000001')
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`workflow schemes fit and are accessible in ${locale} ${theme}`, async ({ page }) => {
    await open(page, '/workflows', locale, theme)
    // Not the hidden button of a closed dialog, the only one while the list loads.
    await page.locator('#workflow-schemes > button').click()
    await expect(page.getByRole('dialog').getByRole('combobox').first()).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
