import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { open } from './helpers'

const root = '/rest/gidora/1/oidc'
async function provider(page: Page, name = 'Example') {
  const handle = createMockServer(name)
  await handle(new Request('http://localhost/rest/gidora/1/session', { method: 'DELETE' }))
  await page.route('**/rest/**', async (route) => {
    const req = route.request()
    const reply = await handle(new Request(req.url(), { method: req.method(), body: req.postData() }))
    await route.fulfill({ status: reply.status, headers: Object.fromEntries(reply.headers), body: await reply.text() })
  })
}

test('keyboard sign-in returns to the account and removal checks the password', async ({ page }) => {
  await provider(page)
  await open(page, '/account')
  const link = page.getByRole('link', { name: 'Sign in with Example' })
  await expect(link).toHaveAttribute('href', root + '/start?return=%2Faccount')
  await page.getByRole('button', { name: 'Sign in' }).focus()
  await page.keyboard.press('Tab')
  await expect(link).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByText('Mei Tanaka', { exact: true }).first()).toBeVisible()
  await page.getByRole('button', { name: 'Remove sign-in link' }).click()
  const dialog = page.getByRole('dialog')
  const submit = dialog.getByRole('button', { name: 'Remove sign-in link' })
  await submit.click()
  await expect(dialog.getByLabel('Current password')).toHaveAccessibleDescription('Enter your password.')
  await expect(dialog.getByLabel('Current password')).toBeFocused()
  await dialog.getByLabel('Current password').fill(crypto.randomUUID())
  await submit.click()
  await expect(page.getByText('Not linked', { exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: /example/i })).toBeFocused()
})

test('People offers removal only for linked accounts', async ({ page }) => {
  await provider(page)
  await open(page, root + '/start?return=/account')
  await page.getByRole('button', { name: 'Sign out' }).click()
  await page.getByLabel('Email address').fill('ada@example.com')
  await page.getByLabel('Password').fill(crypto.randomUUID())
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('link', { name: 'People' }).first()).toBeVisible()
  await open(page, '/people')
  const remove = page.getByRole('listitem').getByRole('button', { name: 'Remove sign-in link' })
  await remove.click()
  await expect(page.getByRole('dialog')).toContainText('Mei Tanaka')
  await page.getByRole('dialog').getByRole('button', { name: 'Remove sign-in link' }).click()
  await expect(remove).toHaveCount(0)
  await expect(page.getByRole('listitem').getByText('Mei Tanaka', { exact: true })).toBeFocused()
})

for (const [code, text] of Object.entries({
  unavailable: 'unavailable', refused: 'refused', expired: 'expired', unverified: 'verify your email',
  'no-account': 'No matching account', inactive: 'inactive', 'unexpected-text': 'could not sign you in',
})) {
  test(`sign-in error ${code} is translated and removed`, async ({ page }) => {
    await provider(page)
    await open(page, '/sign-in?to=/account&error=oidc-' + code)
    await expect(page.getByRole('alert').filter({ hasText: text })).toBeVisible()
    await expect(page).toHaveURL('/sign-in?to=/account')
    await expect(page.locator('body')).not.toContainText('oidc-' + code)
    await page.reload()
    await expect(page.getByLabel('Password')).toBeVisible()
    await expect(page.getByText(text)).toHaveCount(0)
  })
}

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`OpenID pages fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    await provider(page, 'Example'.repeat(12))
    await open(page, '/sign-in?to=/account&error=oidc-expired', locale, theme)
    const link = page.locator('a[href*="/oidc/start"]')
    await expect(link).toBeVisible()
    for (const account of [false, true]) {
      if (account) {
        await link.click()
        await expect(page.getByRole('heading', { name: /example/i })).toBeVisible()
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}

test('a failed provider round trip keeps the requested page for a retry', async ({ page }) => {
  await provider(page)
  await page.route('**/oidc/start?*', (route) => route.fulfill({
    status: 302, headers: { location: '/sign-in?error=oidc-expired' },
  }), { times: 1 })
  await open(page, '/account?view=links#top')
  const link = page.getByRole('link', { name: 'Sign in with Example' })
  await link.click()
  await expect(page.getByText(/attempt expired/)).toBeVisible()
  await expect(link).toHaveAttribute('href', root + '/start?return=%2Faccount%3Fview%3Dlinks%23top')
  await link.click()
  await expect(page).toHaveURL('/account?view=links#top')
})

test('password sign-in still works if provider settings fail', async ({ page }) => {
  await provider(page)
  await page.route('**/1/oidc', (route) => route.abort())
  await open(page, '/account')
  await page.getByLabel('Email address').fill('mei@example.com')
  await page.getByLabel('Password').fill(crypto.randomUUID())
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByText('Mei Tanaka', { exact: true }).first()).toBeVisible()
})

test('a linked account without a password gets instructions instead of removal', async ({ page }) => {
  await provider(page)
  await page.route('**/oidc/link', (route) => route.fulfill({ json: { name: 'Example', linked: true, hasPassword: false } }))
  await open(page, root + '/start?return=/account')
  await expect(page.getByText(/You need a password/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Remove sign-in link' })).toHaveCount(0)
})
