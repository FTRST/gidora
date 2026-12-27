import { expect, test } from '@playwright/test'
import { checkPage, open } from './helpers'

const path = '/rest/gidora/1/notification-settings'
const everything = { assignment: 'all', mention: 'all', status: 'all', comment: 'all', update: 'all', message: 'all', rule: 'all' }

// Everyone here signs in as the same person, so the choices are not really saved.
test('choose events, also without email', async ({ page }) => {
  let saved = { ...everything, mention: 'app' }
  let sent: unknown
  await page.route('**' + path, async (route) => {
    if (route.request().method() === 'GET') return route.fulfill({ json: saved })
    sent = route.request().postDataJSON()
    saved = { ...saved, ...sent as object }
    return route.fulfill({ status: 204 })
  })
  await open(page, '/account')
  const section = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Notifications', exact: true }) })
  const edit = section.getByRole('button', { name: 'Edit settings' })
  const now = section.locator('dl > div').filter({ hasText: 'An issue changes its status' })
  await expect(now).toContainText('In the app')
  await edit.click()
  const dialog = page.getByRole('dialog', { name: 'Notifications' })
  const status = page.getByRole('combobox', { name: 'An issue changes its status' })
  const mention = page.getByRole('combobox', { name: 'Someone mentions you' })
  // This server can't send email.
  await expect(status.getByRole('option')).toHaveText(['In the app', 'Not at all'])
  await expect(mention).toHaveValue('all')
  await status.selectOption({ label: 'Not at all' })
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(edit).toBeFocused()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  expect(sent).toEqual({ status: 'none' })
  await page.reload()
  await expect(now).toContainText('Not at all')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the choices fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    await page.route('**/rest/gidora/1/session', async (route) => {
      const response = await route.fetch()
      await route.fulfill({ response, json: { ...await response.json(), email: true } })
    })
    await open(page, '/account', locale, theme)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    const edit = page.locator('[aria-describedby=notification-settings-title]')
    await expect(edit).toBeVisible()
    await fits()
    await edit.click()
    await expect(page.locator('dialog[open] select').first().locator('option')).toHaveCount(3)
    await fits()
  })
}
