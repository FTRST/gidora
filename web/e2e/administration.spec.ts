import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, checkPage, open } from './helpers'

test.beforeEach(({ page }) => answerWith(page, createMockServer()))

test('announcements are plain text and dismissal lasts until the text changes', async ({ page }) => {
  await open(page, '/people/server')
  const dialog = page.getByRole('dialog', { name: 'Server settings' })
  const edit = page.getByRole('button', { name: 'Edit settings' })
  const message = dialog.getByRole('textbox', { name: 'Announcement' })
  await edit.click()
  await message.fill('<b>Hello</b>')
  await dialog.getByLabel('Show announcement').check()
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await dialog.getByRole('textbox', { name: 'Days to keep log entries' }).fill('1')
  await save.click()
  await expect(dialog.getByRole('textbox', { name: 'Days to keep log entries' })).toBeFocused()
  await dialog.getByRole('textbox', { name: 'Days to keep log entries' }).fill('365')
  await save.click()
  await expect(dialog).toBeHidden()
  await expect(edit).toBeFocused()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  await expect(page.getByText('<b>Hello</b>', { exact: true }).first()).toBeVisible()
  await page.getByRole('button', { name: 'Dismiss announcement' }).click()
  await page.reload()
  await expect(page.locator('main dl')).toContainText('<b>Hello</b>')
  await expect(page.getByRole('button', { name: 'Dismiss announcement' })).toHaveCount(0)
  await edit.click()
  await expect(message).toHaveValue('<b>Hello</b>')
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
      const fits = async () => {
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
        await checkPage(page)
      }
      if (path === 'server') await expect(page.locator('main dl')).toBeVisible()
      else await page.locator('summary').first().click()
      await fits()
      if (path === 'audit') continue
      await page.locator('main button').first().click()
      await expect(page.locator('dialog[open] textarea')).toBeVisible()
      await fits()
    }
  })
}
