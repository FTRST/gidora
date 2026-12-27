import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, newIssue, open } from './helpers'

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`bulk selection in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 740 })
    const key = await newIssue(page.request)
    await open(page, '/search?jql=key%3D' + key, locale, theme)
    const box = page.getByRole('checkbox', { name: new RegExp(key) }).first()
    await box.press('Space')
    await expect(box).toBeChecked()
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await check()
    await page.locator('[data-bulk]').click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await check()
    await page.keyboard.press('Escape')
    await page.goto('/bulk')
    await page.locator('main h1').waitFor()
    await check()
  })
}

test('review a label change, return to its progress and confirm the delete count', async ({ page }) => {
  await answerWith(page, createMockServer())
  const key = 'DEMO-1'
  const search = '/search?jql=key%3D' + key
  await open(page, search)
  const select = page.getByRole('button', { name: 'Select issues on this page' })
  await select.click()
  const start = page.getByRole('button', { name: 'Change selected issues' })
  await start.press('Enter')
  const dialog = page.getByRole('dialog')
  const next = dialog.getByRole('button', { name: 'Next' })
  await next.click()
  await dialog.getByLabel('Field to change').selectOption('labels')
  await dialog.getByLabel('Labels', { exact: true }).fill('followup')
  await next.click()
  await expect(dialog.getByText('Issues selected: 1')).toBeVisible()
  await dialog.getByRole('button', { name: 'Start changes' }).click()
  await expect(page.getByText('Bulk change finished')).toBeVisible()
  const job = page.url()
  await page.getByRole('link', { name: 'Recent changes' }).click()
  await page.getByRole('link', { name: /Edit a field/ }).first().click()
  await expect(page).toHaveURL(job)
  await expect(page.getByText('Done: 1 · Failed: 0 · Left: 0')).toBeVisible()
  await page.goto(search)
  await select.click()
  await start.click()
  await dialog.getByLabel('Action').selectOption('delete')
  await next.click()
  await expect(dialog.getByText('Delete these issues permanently? Total: 1')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(start).toBeFocused()
})
