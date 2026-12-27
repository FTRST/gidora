import { expect, test, type Page } from '@playwright/test'
import { checkPage, open } from './helpers'
import { password } from './setup'

test.use({ storageState: { cookies: [], origins: [] } })
const email = () => process.env.E2E_EMAIL!

async function signIn(page: Page, secret = password) {
  await page.getByLabel('Email address').fill(email())
  await page.getByLabel('Password').fill(secret)
  await page.getByRole('button', { name: 'Sign in' }).click()
}

test('signing in leads to the page that was asked for', async ({ page }) => {
  await open(page, '/backlog?project=DEMO')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in')
  await expect(page.getByRole('navigation')).toHaveCount(0)

  await signIn(page, 'not the password')
  await expect(page.getByRole('alert').getByText('The email address or password is wrong.')).toBeVisible()
  await signIn(page)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Backlog')
  await expect(page).toHaveURL('/backlog?project=DEMO')
})

test('after too many attempts it says how long to wait', async ({ page }) => {
  await open(page, '/sign-in')
  await page.route('**/rest/gidora/1/session', (route) => route.request().method() === 'POST'
    ? route.fulfill({ status: 429, headers: { 'Retry-After': '900' }, json: { errorMessages: [], errors: {} } })
    : route.fallback())
  await signIn(page)
  await expect(page.getByRole('alert').getByText('Too many attempts. Wait 15 minutes, then try again.')).toBeVisible()
  await checkPage(page)
})

test('empty fields say what to do', async ({ page }) => {
  await open(page, '/sign-in')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByLabel('Email address')).toHaveAccessibleDescription('Enter your email address.')
  await expect(page.getByLabel('Password')).toHaveAccessibleDescription('Enter your password.')
})

test('an address outside the app is not followed after signing in', async ({ page }) => {
  await open(page, '/sign-in?to=//example.com/')
  await signIn(page)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home')
  await expect(page).toHaveURL('/')
})

test('signing out, and a session that ends elsewhere, both lead to signing in', async ({ page }) => {
  await open(page, '/account')
  await signIn(page)
  await expect(page.getByText(email())).toBeVisible()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in')
  await page.goto('/board')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in')

  await signIn(page)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Board')
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home')
  await page.context().clearCookies()
  // A request in the background may notice first, and take the link away.
  await page.getByRole('link', { name: 'Your account' }).click({ timeout: 5000 }).catch(() => {})
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Sign in')
})

test('an API token works until it is deleted', async ({ page, playwright, baseURL }) => {
  await open(page, '/account')
  await signIn(page)
  const name = `Script ${Date.now()}`
  await page.getByRole('button', { name: 'Create API token' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Create API token' }).click()
  await expect(dialog.getByLabel('Name')).toHaveAccessibleDescription(/Enter a name/)
  await dialog.getByLabel('Name').fill(name)
  await dialog.getByRole('button', { name: 'Create API token' }).click()
  await expect(dialog.getByLabel('API token')).toBeFocused()
  const token = await dialog.getByLabel('API token').inputValue()
  await dialog.getByRole('button', { name: 'Close' }).last().click()

  const script = await playwright.request.newContext({
    baseURL: baseURL!,
    extraHTTPHeaders: { Authorization: `Basic ${Buffer.from(`${email()}:${token}`).toString('base64')}` },
  })
  expect((await script.get('/rest/api/3/myself')).status()).toBe(200)

  const row = page.getByRole('listitem').filter({ hasText: name })
  await row.getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog).toBeHidden()
  await expect(row).toHaveCount(0)
  expect((await script.get('/rest/api/3/myself')).status()).toBe(401)
  await script.dispose()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the sign-in page in ${locale}, ${theme}: fits the window and passes accessibility checks`, async ({ page }) => {
    await open(page, '/sign-in', locale, theme)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}
