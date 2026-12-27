import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { open } from './helpers'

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
  const status = page.getByRole('combobox', { name: 'An issue changes its status' })
  const mention = page.getByRole('combobox', { name: 'Someone mentions you' })
  // This server can't send email.
  await expect(status.getByRole('option')).toHaveText(['In the app', 'Not at all'])
  await expect(mention).toHaveValue('all')
  await status.selectOption({ label: 'Not at all' })
  const form = page.locator('form').filter({ has: status })
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  expect(sent).toEqual({ status: 'none' })
  await page.reload()
  await expect(status).toHaveValue('none')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the choices fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    await page.route('**/rest/gidora/1/session', async (route) => {
      const response = await route.fetch()
      await route.fulfill({ response, json: { ...await response.json(), email: true } })
    })
    await open(page, '/account', locale, theme)
    const choice = page.locator('main select').first()
    await expect(choice.locator('option')).toHaveCount(3)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
