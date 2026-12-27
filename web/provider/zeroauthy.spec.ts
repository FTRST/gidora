import { expect, test, type Page } from '@playwright/test'

/** Goes to zeroauthy from Gidora's sign-in page and signs in there. */
async function signIn(page: Page, person: string) {
  await page.goto('/account')
  await page.getByRole('link', { name: 'Sign in with zeroauthy' }).click()
  await expect(page).toHaveURL(/^https:\/\/localhost:8443\//)
  await page.locator('#username').fill(`${person}@example.test`)
  await page.locator('#password').fill('Only-For-The-Check-1')
  await page.locator('button[type=submit]').first().click()
}

test('a verified address links the account, and the link works again', async ({ page }) => {
  await signIn(page, 'ada')
  await expect(page).toHaveURL('/account')
  await expect(page.getByText('Linked', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Sign out' }).click()
  // Leaving earlier can cancel the request.
  await expect(page).toHaveURL(/\/sign-in/)

  // Signing out of Gidora leaves zeroauthy signed in, so it doesn't ask again.
  await page.goto('/account')
  await page.getByRole('link', { name: 'Sign in with zeroauthy' }).click()
  await expect(page).toHaveURL('/account')
  await expect(page.getByText('Linked', { exact: true })).toBeVisible()
})

for (const [person, message] of [
  ['bob', 'The provider could not verify your email address.'],
  ['carol', 'No matching account was found.'],
] as const) {
  test(`${person} is refused: ${message}`, async ({ page }) => {
    await signIn(page, person)
    await expect(page.getByRole('alert').filter({ hasText: message })).toBeVisible()
    await expect(page).toHaveURL(/^http:\/\/127\.0\.0\.1:8080\/sign-in/)
    expect((await page.request.get('/rest/api/3/myself')).status()).toBe(401)
  })
}

// Last, because it changes who gets in.
test('an administrator lets a domain in and turns passwords off', async ({ page, browser }) => {
  await signIn(page, 'ada')
  await expect(page).toHaveURL('/account')
  await page.goto('/people/sign-in')
  await page.getByLabel('Email domains whose people get an account').fill('example.test')
  await page.getByRole('checkbox', { name: 'Allow signing in with a password' }).uncheck()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Settings saved.')).toBeVisible()

  const other = await browser.newPage({ baseURL: 'http://127.0.0.1:8080', ignoreHTTPSErrors: true })
  await other.goto('/sign-in')
  await expect(other.getByRole('link', { name: 'Sign in with zeroauthy' })).toBeVisible()
  await expect(other.getByLabel('Password')).toHaveCount(0)
  await signIn(other, 'carol')
  await expect(other).toHaveURL('/account')
  await expect(other.getByText('Carol Elsewhere')).toBeVisible()
})
