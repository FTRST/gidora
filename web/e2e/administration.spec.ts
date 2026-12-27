import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'

test.beforeEach(({ page }) => answerWith(page, createMockServer()))

test('announcements are plain text and dismissal lasts until the text changes', async ({ page }) => {
  await open(page, '/people/server')
  const message = page.getByRole('textbox', { name: 'Announcement' })
  await message.fill('<b>Hello</b>')
  await page.getByLabel('Show announcement').check()
  const save = page.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  await expect(page.getByText('<b>Hello</b>', { exact: true }).first()).toBeVisible()
  await page.getByRole('button', { name: 'Dismiss announcement' }).click()
  await page.reload()
  await expect(message).toHaveValue('<b>Hello</b>')
  await expect(page.getByRole('button', { name: 'Dismiss announcement' })).toHaveCount(0)
  await message.fill('New notice')
  await save.click()
  await expect(page.getByRole('button', { name: 'Dismiss announcement' })).toBeVisible()
  await open(page, '/people/audit')
  await page.locator('summary').first().click()
  await expect(page.locator('details[open]')).toContainText('Ada Bello')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test('administration fits and is accessible in ' + locale, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    for (const path of ['server', 'audit']) {
      await open(page, '/people/' + path, locale, theme)
      if (path === 'server') await expect(page.locator('textarea')).toBeVisible()
      else await page.locator('summary').first().click()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}
