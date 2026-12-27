import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'

const providers = [{ id: 'main', name: 'Example', signOut: true }, { id: 'partners', name: 'Partners' }]
const settings = '/people/sign-in'

/** A server of its own, where Ada, an administrator, is signed in with a password. */
async function serve(page: Page) {
  const handle = createMockServer(providers)
  await answerWith(page, handle)
  return () => handle(new Request('http://localhost/rest/gidora/1/session', { method: 'DELETE' }))
}
const signOut = (page: Page) => page.getByRole('button', { name: 'Sign out' }).click()

test('signing out goes on to the provider and comes back', async ({ page }) => {
  await (await serve(page))()
  await open(page, '/rest/gidora/1/oidc/start?return=/account')
  const gone = page.waitForRequest('**/oidc/signed-out?state=mock')
  await signOut(page)
  await gone
  await expect(page.getByText('You are signed out of Gidora and at the provider.')).toBeVisible()
  await expect(page).toHaveURL('/sign-in')
  await page.reload()
  await expect(page.getByLabel('Password')).toBeVisible()
  await expect(page.getByText(/You are signed out/)).toHaveCount(0)
})

test('a session with a password ends here', async ({ page }) => {
  await serve(page)
  await open(page, '/account')
  let asked = false
  page.on('request', (r) => { asked ||= r.url().includes('/signed-out') })
  await signOut(page)
  await expect(page.getByLabel('Password', { exact: true })).toBeVisible()
  await expect(page).toHaveURL('/sign-in?to=/account')
  await expect(page.getByText(/You are signed out/)).toHaveCount(0)
  expect(asked).toBe(false)
})

const problem = (groupsProblem: string) => ({
  passwords: true, viaProvider: false, accountDomains: [], administratorGroups: ['Root'], groups: [], groupsProvider: 'main', groupsSource: 'signIn',
  providers: [
    { id: 'main', name: 'Example', groupsClaim: 'https://example.org/realm_access.roles', signOut: true, groupsProblem, groupsProblemAt: '2026-12-24T10:00:00.000Z' },
    { id: 'partners', name: 'Partners', groupsClaim: 'groups', signOut: false },
  ],
})

test('the settings say how providers are set up and what is wrong with groups', async ({ page }) => {
  await serve(page)
  await open(page, settings)
  const provider = (name: string) => page.locator('section').filter({ has: page.getByRole('heading', { name: 'Provider settings on the server' }) }).getByRole('listitem').filter({ hasText: name })
  await expect(provider('Example')).toContainText('sign out there too')
  await expect(provider('Partners')).toContainText('leaves people signed in')
  await expect(page.getByText(/^Last problem/)).toHaveCount(0)
  for (const [code, text] of [['missing', 'sent no groups'], ['unusable', '1,000 names'], ['userinfo', 'log has the details'], ['person', 'another person']] as const) {
    await page.route('**/rest/gidora/1/sign-in-settings', (route) => route.fulfill({ json: problem(code) }), { times: 1 })
    await page.reload()
    await expect(page.getByText(/^Last problem: .*2026/)).toBeVisible()
    await expect(page.locator('#mappings')).toContainText(text)
    await expect(provider('Example')).toContainText('https://example.org/realm_access.roles')
  }
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`signing out at the provider fits and is accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    const leave = await serve(page)
    await page.route('**/rest/gidora/1/sign-in-settings', (route) => route.fulfill({ json: problem('missing') }))
    await open(page, settings, locale, theme)
    await expect(page.locator('#mappings')).toContainText('2026')
    await check()
    await leave()
    await open(page, '/rest/gidora/1/oidc/signed-out?state=mock', locale, theme)
    await expect(page.locator('main p[role=status]')).not.toBeEmpty()
    await check()
  })
}
