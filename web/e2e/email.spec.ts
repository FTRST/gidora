import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { open } from './helpers'

/** This server has no mail server, so the answers about email are made up. */
async function withEmail(page: Page) {
  await page.route('**/rest/gidora/1/session', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), email: true } })
  })
  await page.route('**/rest/gidora/1/email', (route) => route.fulfill({ json: { server: 'smtp.example.com:587', from: 'Gidora <gidora@example.com>' } }))
}

test('says that email is not set up', async ({ page }) => {
  await open(page, '/people')
  await page.getByRole('link', { name: 'Email', exact: true }).click()
  await expect(page.getByText('Email isn’t set up')).toBeVisible()
  await page.goto('/account')
  await expect(page.getByRole('heading', { name: 'Automatic watching' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Notifications by email' })).toHaveCount(0)
})

test('send a test message and see why it failed', async ({ page }) => {
  await withEmail(page)
  let status = 502
  await page.route('**/rest/gidora/1/email/test', (route) => status === 204
    ? route.fulfill({ status })
    : route.fulfill({ status, json: { errorMessages: ['535 wrong password'], errors: {} } }))
  await open(page, '/people/email')
  await expect(page.getByText('smtp.example.com:587')).toBeVisible()
  const send = page.getByRole('button', { name: 'Send yourself a test message' })
  await send.click()
  await expect(page.getByRole('alert').filter({ hasText: '535 wrong password' })).toBeVisible()
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  status = 204
  await send.click()
  await expect(page.getByText(/The mail server accepted the message/)).toBeVisible()
  await expect(page.getByText('535 wrong password')).toHaveCount(0)
})

test('email a password link', async ({ page }) => {
  await withEmail(page)
  let sent = ''
  await page.route('**/rest/gidora/1/email/password-link', (route) => {
    sent = route.request().postDataJSON().token
    return route.fulfill({ status: 204 })
  })
  await open(page, '/people')
  await page.getByRole('button', { name: 'Add person' }).click()
  const dialog = page.getByRole('dialog')
  const email = `mei-${crypto.randomUUID()}@example.com`
  await dialog.getByLabel('Name').fill('Mei Tanaka')
  await dialog.getByLabel('Email address').fill(email)
  await dialog.getByRole('button', { name: 'Add person' }).click()
  const link = await dialog.getByRole('textbox', { name: 'Password link' }).inputValue()
  await dialog.getByRole('button', { name: 'Send by email' }).click()
  await expect(dialog.getByText(email)).toBeVisible()
  expect(link.endsWith('#' + sent)).toBe(true)
})

test('turn emails off and on', async ({ page }) => {
  await withEmail(page)
  await open(page, '/account')
  await page.getByRole('button', { name: 'Turn off emails' }).click()
  await page.getByRole('button', { name: 'Turn on emails' }).click()
  await expect(page.getByRole('button', { name: 'Turn off emails' })).toBeVisible()
})

test('stop emails without signing in', async ({ browser, baseURL }) => {
  const page = await browser.newPage({ baseURL, storageState: { cookies: [], origins: [] } })
  await open(page, '/email/stop/wrong')
  await page.getByRole('button', { name: 'Stop these emails' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'This link doesn’t work.' })).toBeVisible()
  await page.route('**/email-stop/*', (route) => route.fulfill({ status: 204 }))
  await page.getByRole('button', { name: 'Stop these emails' }).click()
  await expect(page.getByText('Done. You won’t get any more of these emails.')).toBeFocused()
  await page.close()
})
