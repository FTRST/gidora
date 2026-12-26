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
