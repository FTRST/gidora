import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, checkPage, choose, open, signInDialog } from './helpers'

type Handle = ReturnType<typeof createMockServer>
const both = [{ id: 'main', name: 'Example' }, { id: 'partners', name: 'Partners' }]

/** A server of its own with these providers. Ada, an administrator, is signed in at first. */
async function serve(page: Page, providers = both, signedOut = true) {
  const handle: Handle = createMockServer(providers)
  if (signedOut) await handle(new Request('http://localhost/rest/gidora/1/session', { method: 'DELETE' }))
  await answerWith(page, handle)
  return handle
}
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

test('links a second provider and removes the first', async ({ page }) => {
  await serve(page)
  await open(page, '/account')
  await expect(page.getByRole('link', { name: /^Sign in with/ })).toHaveText(['Sign in with Example', 'Sign in with Partners'])

  // The address alone isn't enough for another provider.
  await page.getByRole('link', { name: 'Sign in with Partners' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'link this provider on your account page' })).toBeVisible()
  await page.getByRole('link', { name: 'Sign in with Example' }).click()
  await expect(page).toHaveURL('/account')

  await button(page, 'Link account, Partners').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('Partners')
  await dialog.getByRole('button', { name: 'Link account' }).click()
  await expect(dialog.getByLabel('Current password')).toBeFocused()
  await expect(dialog.getByLabel('Current password')).toHaveAccessibleDescription('Enter your password.')
  await dialog.getByLabel('Current password').fill(crypto.randomUUID())
  await dialog.getByRole('button', { name: 'Link account' }).click()
  await expect(page.getByText('Linked', { exact: true })).toHaveCount(2)
  await expect(page).toHaveURL('/account')

  await button(page, 'Remove sign-in link, Example').click()
  await dialog.getByLabel('Current password').fill(crypto.randomUUID())
  await dialog.getByRole('button', { name: 'Remove sign-in link' }).click()
  await expect(page.getByText('Not linked', { exact: true })).toHaveCount(1)
  await expect(page.getByRole('heading', { name: /example/i })).toBeFocused()
  await expect(button(page, 'Link account, Example')).toBeVisible()

  await page.getByRole('button', { name: 'Sign out' }).click()
  await page.getByRole('link', { name: 'Sign in with Partners' }).click()
  await expect(page.getByText('Mei Tanaka', { exact: true }).first()).toBeVisible()
})

test('without a password, one link stays', async ({ page }) => {
  await serve(page)
  const links = [{ ...both[0], linked: true, available: true }, { ...both[1], linked: true, available: true }]
  await page.route('**/oidc/link', (route) => {
    if (route.request().method() !== 'DELETE') return route.fulfill({ json: { hasPassword: false, links } })
    links[1]!.linked = false
    return route.fulfill({ status: 204 })
  })
  await open(page, '/rest/gidora/1/oidc/start?return=/account')
  await button(page, 'Remove sign-in link, Partners').click()
  await expect(page.getByRole('dialog').getByLabel('Current password')).toHaveCount(0)
  await page.getByRole('dialog').getByRole('button', { name: 'Remove sign-in link' }).click()
  await expect(page.getByText(/You need a password/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Remove sign-in link' })).toHaveCount(0)
})

test('says why an account was not linked', async ({ page }) => {
  await serve(page, both, false)
  await open(page, '/account?error=oidc-taken')
  await expect(page.getByRole('alert').filter({ hasText: 'belongs to another account' })).toBeVisible()
  await expect(page).toHaveURL('/account')
  await open(page, '/account?error=oidc-refused')
  await expect(page.getByRole('alert').filter({ hasText: 'was not linked' })).toBeVisible()
})

test('a provider that cannot be reached is reported in the dialog', async ({ page }) => {
  await serve(page, both, false)
  await open(page, '/account')
  await button(page, 'Link account, Partners').click()
  await page.route('**/oidc/link', (route) => route.fulfill({ status: 503, json: { errorMessages: [], errors: {} } }))
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Current password').fill(crypto.randomUUID())
  await dialog.getByRole('button', { name: 'Link account' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'was not linked' })).toBeVisible()
})

test('domains and groups name their provider', async ({ page }) => {
  await serve(page, both, false)
  await open(page, '/people/sign-in')
  const dialog = await signInDialog(page)
  const domains = (name: string) => page.getByRole('textbox', { name: new RegExp(`get an account through .?${name}`) })
  await domains('Example').fill('example.com')
  await domains('Partners').fill('example.org\nexample.net')
  await dialog.getByRole('tab', { name: 'Groups' }).click()
  const decides = page.getByLabel('Provider that decides about groups and administrators')
  await expect(decides).toHaveValue('main')
  await decides.selectOption('partners')
  await page.getByRole('button', { name: 'Add entry' }).click()
  await page.getByLabel('Group at the provider').fill('Team A')
  await choose(page.getByLabel('Group in Gidora'), 'Customer support')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  await expect(dialog).toBeHidden()
  await page.reload()
  await expect(page.locator('main dl').last()).toContainText(/Partners.*Team A.*Customer support/)
  await signInDialog(page)
  await expect(domains('Example')).toHaveValue('example.com')
  await expect(domains('Partners')).toHaveValue('example.org\nexample.net')
  await dialog.getByRole('tab', { name: 'Groups' }).click()
  await expect(decides).toHaveValue('partners')
  await page.goto('/people/groups')
  await expect(page.getByText('Managed by Partners')).toBeVisible()
})

test('settings still show a provider that is gone', async ({ page }) => {
  await serve(page, both.slice(0, 1), false)
  await page.route('**/rest/gidora/1/sign-in-settings', (route) => route.fulfill({ json: {
    passwords: true, viaProvider: false, providers: both.slice(0, 1), administratorGroups: ['Root'], groups: [],
    accountDomains: [{ domain: 'example.org', provider: 'partners' }], groupsProvider: 'partners', groupsSource: 'signIn',
  } }))
  await open(page, '/people/sign-in')
  await expect(page.locator('main dl').first()).toContainText(/partners.* \(not set up\)/)
  await expect(page.locator('main dl').last()).toContainText(/is not set up/)
  const dialog = await signInDialog(page)
  await expect(dialog.getByRole('textbox', { name: /partners.* \(not set up\)/ })).toHaveValue('example.org')
  await dialog.getByRole('tab', { name: 'Groups' }).click()
  const decides = page.getByLabel('Provider that decides about groups and administrators')
  await expect(decides).toHaveValue('partners')
  await expect(decides).toHaveAccessibleDescription(/is not set up/)
  await decides.selectOption('main')
  await expect(decides).toHaveAccessibleDescription(/leaves groups and administrators as they are/)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`several providers fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const long = [{ id: 'main', name: 'Example'.repeat(12) }, { id: 'partners', name: 'Partners and their many helpers '.repeat(3).trim() }]
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    const handle = await serve(page, long)
    await open(page, '/sign-in?to=/account', locale, theme)
    const buttons = page.locator('a[href*="/oidc/start"]')
    await expect(buttons).toHaveCount(2)
    await check()
    await buttons.first().click()
    await expect(page.getByRole('heading', { name: /partners/i })).toBeVisible()
    await check()
    await page.locator('section').filter({ has: page.getByRole('heading', { name: /partners/i }) }).getByRole('button').click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await check()

    await handle(new Request('http://localhost/rest/gidora/1/session', { method: 'POST', body: JSON.stringify({ email: 'ada@example.com', password: 'any' }) }))
    await open(page, '/people/sign-in', locale, theme)
    await expect(page.locator('main dl').first()).toBeVisible()
    await check()
    const dialog = await signInDialog(page)
    await check()
    await dialog.getByRole('tab').last().click()
    await expect(dialog.locator('#mappings select').first()).toBeVisible()
    await check()
  })
}
