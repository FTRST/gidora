import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { open } from './helpers'

/** A server of its own with a provider, where Ada, an administrator, is signed in. */
async function provider(page: Page, name = 'Example') {
  const handle = createMockServer(name)
  await page.route('**/rest/**', async (route) => {
    const req = route.request()
    const reply = await handle(new Request(req.url(), { method: req.method(), body: req.postData() }))
    await route.fulfill({ status: reply.status, headers: Object.fromEntries(reply.headers), body: await reply.text() })
  })
  return async (groups: object[], administratorGroups: string[] = []) => {
    const body = JSON.stringify({ passwords: true, accountDomains: [], groups, administratorGroups })
    const reply = await handle(new Request('http://localhost/rest/gidora/1/sign-in-settings', { method: 'PUT', body }))
    expect(reply.status).toBe(204)
  }
}
const settings = '/people/sign-in'
const support = { providerGroup: 'Team A', groupId: 'group-support' }

test('an administrator maps a group, which nobody can change by hand then', async ({ page }) => {
  await provider(page)
  await open(page, settings)
  await page.getByRole('button', { name: 'Add entry' }).click()
  const name = page.getByLabel('Group at the provider')
  const group = page.getByLabel('Group in Gidora')
  await expect(name).toBeFocused()
  await expect(group.getByRole('option', { name: 'gidora-users' })).toHaveCount(0)
  await name.fill('Team A')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(group).toBeFocused()
  await expect(group).toHaveAccessibleDescription('Choose a group')
  await group.selectOption({ label: 'Customer support' })
  const admins = page.getByLabel('Provider groups whose members are server administrators')
  await expect(admins).toHaveAccessibleDescription(/even if someone got them by hand/)
  await admins.fill('Root, all\n\n Staff ')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  await page.reload()
  await expect(name).toHaveValue('Team A')
  await expect(group).toHaveValue('group-support')
  await expect(admins).toHaveValue('Root, all\nStaff')

  await page.goto('/people/groups')
  const row = page.getByRole('listitem').filter({ hasText: 'Customer support' })
  await expect(row).toContainText('Managed by Example')
  await expect(page.getByText('Managed by Example')).toHaveCount(1)
  await row.getByRole('link', { name: 'Customer support' }).click()
  await expect(page.getByText('Managed by Example')).toBeVisible()
  await expect(page.getByRole('listitem').filter({ hasText: 'Mei Tanaka' })).toBeVisible()
  await expect(page.getByLabel('Person')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Remove from group' })).toHaveCount(0)
})

test('removing the last entry gives the group back', async ({ page }) => {
  await (await provider(page))([support])
  await open(page, settings)
  await page.getByRole('button', { name: 'Remove entry, Team A' }).click()
  await expect(page.getByRole('button', { name: 'Add entry' })).toBeFocused()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  await page.goto('/people/groups/group-support')
  await expect(page.getByLabel('Person')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Remove from group' }).first()).toBeVisible()
})

test('entries can be removed after the provider is gone', async ({ page }) => {
  const save = await provider(page, '')
  await open(page, settings)
  await expect(page.getByText('No sign-in provider')).toBeVisible()
  await save([support])
  await page.reload()
  await expect(page.getByLabel('Group at the provider')).toHaveValue('Team A')
  await page.goto('/people/groups')
  await expect(page.getByText('Managed by the identity provider')).toBeVisible()
})

test('says when a chosen group was deleted meanwhile', async ({ page }) => {
  const save = await provider(page)
  await save([support])
  await open(page, settings)
  await page.getByLabel('Group at the provider').fill('Team B')
  await page.route('**/rest/gidora/1/sign-in-settings', (route) => route.fulfill({ status: 400, json: { errorMessages: [], errors: { groups: 'Gone.' } } }), { times: 1 })
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText(/no longer exists/)).toBeVisible()
  await expect(page.getByLabel('Group at the provider')).toHaveValue('Team B')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`provider groups fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    const long = 'x'.repeat(80)
    await (await provider(page, long))([support, { ...support, providerGroup: long }], [long])
    for (const [path, content] of [[settings, '#mappings select'], ['/people/groups', 'main li'], ['/people/groups/group-support', 'main li']] as const) {
      await open(page, path, locale, theme)
      await expect(page.locator(content).first()).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}
