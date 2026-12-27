import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, checkPage, choose, open, signInDialog } from './helpers'

type Managed = { accountId: string; provider: string; active: boolean }[]
/** A server of its own with a provider, where Ada, an administrator, is signed in. */
async function serve(page: Page, managed: Managed = [], name = 'Example') {
  const handle = createMockServer(name, managed)
  await answerWith(page, handle)
}
const settings = '/people/sign-in'
const provisioning = '**/rest/gidora/1/provisioning'

test('makes, replaces and removes the access token of a provider', async ({ page }) => {
  await serve(page, [{ accountId: 'user-mei', provider: 'main', active: true }])
  await open(page, settings)
  const dialog = page.getByRole('dialog')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await expect(page.getByRole('textbox', { name: 'Address for the provider' })).toHaveValue(new URL('/rest/gidora/1/scim/v2', page.url()).href)
  await expect(page.getByText('No access token')).toBeVisible()
  await expect(button('Create access token')).toHaveAccessibleDescription('Example')

  await button('Create access token').click()
  await expect(dialog.getByRole('checkbox')).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Create access token' }).click()
  const token = dialog.getByLabel('New access token')
  await expect(token).toBeFocused()
  const first = await token.inputValue()
  expect(first).toMatch(/^gidora_scim_/)
  await dialog.getByRole('button', { name: 'Close' }).last().click()
  await expect(button('Replace access token')).toBeFocused()
  await expect(page.getByText('The provider hasn’t sent a request yet.')).toBeVisible()

  const sent = page.waitForRequest((r) => r.url().endsWith('/provisioning/main/token'))
  await button('Replace access token').click()
  await expect(dialog.getByRole('checkbox', { name: 'Keep the current token working for 24 hours' })).toBeChecked()
  await dialog.getByRole('button', { name: 'Replace access token' }).click()
  expect((await sent).postDataJSON()).toEqual({ keepOld: true })
  await expect(token).not.toHaveValue(first)
  await page.keyboard.press('Escape')
  await expect(page.getByText(/^The former token works until/)).toBeVisible()

  await button('Remove access').click()
  await expect(dialog.getByRole('checkbox', { name: 'Manage its accounts in Gidora from now on' })).not.toBeChecked()
  await dialog.getByRole('button', { name: 'Remove access' }).click()
  await expect(page.getByText('No access token')).toBeVisible()
  await expect(page.getByText('Accounts that this provider manages: 1')).toBeVisible()

  // The accounts can still be given back afterwards.
  await button('Manage in Gidora').click()
  await dialog.getByRole('button', { name: 'Manage in Gidora' }).click()
  await expect(button('Manage in Gidora')).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Example' })).toBeFocused()
})

test('a new token stays visible when the list cannot be loaded again', async ({ page }) => {
  await serve(page)
  await open(page, settings)
  await page.getByRole('button', { name: 'Create access token' }).click()
  await page.route(provisioning, (route) => route.fulfill({ status: 500, json: {} }))
  const dialog = page.getByRole('dialog')
  const again = page.waitForResponse((r) => r.url().endsWith('/provisioning'))
  await dialog.getByRole('button', { name: 'Create access token' }).click()
  await again
  await expect(dialog.getByLabel('New access token')).toHaveValue(/^gidora_scim_/)
  await dialog.getByRole('button', { name: 'Close' }).last().click()
  await page.unroute(provisioning)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByRole('button', { name: 'Replace access token' })).toBeVisible()
})

test('groups can come with SCIM once the provider has a token', async ({ page }) => {
  await serve(page)
  await open(page, settings)
  const source = page.getByLabel('How the provider sends its groups')
  await expect(page.getByRole('button', { name: 'Create access token' })).toBeVisible()
  let form = await signInDialog(page, true)
  await expect(form.getByLabel('Provider groups')).toBeVisible()
  await expect(source).toHaveCount(0)
  await form.getByRole('button', { name: 'Cancel' }).click()
  await expect(form).toBeHidden()
  await page.getByRole('button', { name: 'Create access token' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Create access token' }).click()
  await dialog.getByRole('button', { name: 'Close' }).last().click()
  await expect(dialog).toBeHidden()
  form = await signInDialog(page, true)
  await expect(source).toHaveValue('signIn')
  await source.selectOption('scim')
  await page.getByRole('button', { name: 'Add entry' }).click()
  await page.getByLabel('Group at the provider').fill('Team A')
  await choose(page.getByLabel('Group in Gidora'), 'Customer support')
  await page.route('**/rest/gidora/1/sign-in-settings', (route) => route.fulfill({ status: 400, json: { errorMessages: [], errors: { groupsSource: 'No.' } } }), { times: 1 })
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(source).toBeFocused()
  await expect(source).toHaveAccessibleDescription(/needs an access token/)
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  await expect(form).toBeHidden()
  await page.reload()
  await signInDialog(page, true)
  await expect(source).toHaveValue('scim')
  await page.goto('/people/groups/group-support')
  await expect(page.getByText(/changes arrive here at once/)).toBeVisible()
  await page.goto(settings)
  await page.getByRole('button', { name: 'Remove access' }).click()
  await dialog.getByRole('button', { name: 'Remove access' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.locator('main dl').last()).toContainText(/no access token any more/)
  await signInDialog(page, true)
  await expect(source).toHaveAccessibleDescription(/no access token any more/)
})

test('People shows who manages an account and lets an administrator take it over', async ({ page }) => {
  await serve(page, [{ accountId: 'user-mei', provider: 'main', active: false }, { accountId: 'user-noam', provider: 'main', active: true }])
  await open(page, '/people')
  const dialog = page.getByRole('dialog')
  const row = (name: string) => page.getByRole('listitem').filter({ hasText: name })
  await expect(row('noam@example.com')).toContainText('Managed by Example')
  await expect(row('Ada Bello')).not.toContainText('Example')
  const mei = row('Mei Tanaka')
  await expect(mei).toContainText('Example deactivated this account.')
  await expect(mei.getByRole('button', { name: 'Reactivate' })).toHaveCount(0)
  await mei.getByRole('button', { name: 'Manage in Gidora' }).click()
  await expect(dialog).toContainText('stays as it is')
  await dialog.getByRole('button', { name: 'Manage in Gidora' }).click()
  await expect(mei).not.toContainText('Example')
  await expect(mei).toContainText('Inactive')
  await mei.getByRole('button', { name: 'Reactivate' }).click()
  await dialog.getByRole('button', { name: 'Reactivate' }).click()
  await expect(mei.getByRole('button', { name: 'Deactivate' })).toBeVisible()
})

test('says why an account that the provider deactivated meanwhile stays inactive', async ({ page }) => {
  await serve(page, [{ accountId: 'user-mei', provider: 'main', active: true }])
  await open(page, '/people')
  const mei = page.getByRole('listitem').filter({ hasText: 'Mei Tanaka' })
  const dialog = page.getByRole('dialog')
  await mei.getByRole('button', { name: 'Deactivate' }).click()
  await dialog.getByRole('button', { name: 'Deactivate' }).click()
  await mei.getByRole('button', { name: 'Reactivate' }).click()
  await page.route('**/people/user-mei', (route) => route.fulfill({ status: 409, json: { errorMessages: [], errors: {} } }))
  await dialog.getByRole('button', { name: 'Reactivate' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'has deactivated this account' })).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`accounts from the provider fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const long = 'Example'.repeat(12)
    await serve(page, [{ accountId: 'user-mei', provider: 'main', active: false }, { accountId: 'user-noam', provider: 'main', active: true }], long)
    const time = '2026-12-01T10:00:00.000Z'
    const access = { id: 'main', name: long, available: true, accounts: 2, tokenCreated: time, oldTokenUntil: time, lastCall: time, problem: 'address', problemAt: time }
    await page.route(provisioning, (route) => route.fulfill({ json: [access, { id: 'former', name: 'former', available: false, accounts: 1 }] }))
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await open(page, settings, locale, theme)
    const buttons = page.locator('li:has(#scim-main) button')
    await expect(buttons).toHaveCount(2)
    await check()
    for (const i of [1, 0]) {
      await buttons.nth(i).click()
      await expect(page.getByRole('dialog').getByRole('checkbox')).toBeVisible()
      await check()
      if (i) await page.keyboard.press('Escape')
    }
    await page.locator('dialog[open] button[type=submit]').click()
    await expect(page.locator('dialog[open] input[readonly]')).toBeFocused()
    await check()
    await open(page, '/people', locale, theme)
    await expect(page.locator('main li').first()).toBeVisible()
    await check()
  })
}
