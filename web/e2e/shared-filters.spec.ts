import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'

const address = '/search?filter=50000' // "Open bugs", which belongs to Ada Bello

/** A server of its own, where people can take turns. */
async function serve(page: Page) {
  const handle = createMockServer()
  const send = async (method: string, path: string, body?: object) => {
    const reply = await handle(new Request('http://localhost' + path, { method, body: body && JSON.stringify(body) }))
    expect(reply.ok, `${method} ${path}`).toBe(true)
    return reply
  }
  const signIn = (name: string) => send('POST', '/rest/gidora/1/session', { email: `${name}@example.com`, password: 'any' })
  await signIn('ada')
  await answerWith(page, handle)
  return { send, signIn }
}
const button = (page: Page, name: string) => page.locator('main').getByRole('button', { name, exact: true })

test('share a filter, and use it as someone else', async ({ page }) => {
  const { signIn } = await serve(page)
  const dialog = page.getByRole('dialog')
  const share = dialog.getByRole('button', { name: 'Share', exact: true })
  await open(page, address)
  await button(page, 'Share').click()
  await expect(dialog.getByText(/will see your name, the filter’s name, its description and the text of its query/)).toBeVisible()
  await expect(dialog.getByText('Only you can see this filter.')).toBeVisible()
  await share.click()
  const project = dialog.getByRole('combobox', { name: 'Project', exact: true })
  await expect(project).toHaveAccessibleDescription('Choose a project')
  await expect(project).toBeFocused()

  await dialog.getByLabel('Share with').selectOption('projectRole')
  await project.selectOption({ index: 1 })
  await dialog.getByLabel('Project role').selectOption({ index: 1 })
  await share.click()
  await expect(dialog.getByRole('listitem')).toHaveText(/^Role /)
  await dialog.getByLabel('Share with').selectOption('authenticated')
  await expect(dialog.getByText('This replaces the entries above.')).toBeVisible()
  await share.click()
  await expect(dialog.getByRole('listitem')).toHaveText(/Everyone signed in/)
  await page.keyboard.press('Escape')
  await expect(button(page, 'Share')).toBeFocused()

  await signIn('mei')
  await page.goto('/filters')
  await page.getByLabel('Find by filter name').fill('open')
  await expect(page.locator('main').getByText(/Belongs to .*Ada Bello/)).toBeVisible()
  await button(page, 'Star').click()
  await expect(button(page, 'Remove star')).toBeVisible()
  await expect(button(page, 'Share')).toHaveCount(0)
  await page.getByRole('link', { name: 'Open bugs' }).click()
  await expect(button(page, 'Save as new')).toBeEnabled()
  for (const name of ['Rename', 'Delete', 'Share']) await expect(button(page, name)).toHaveCount(0)
  await page.getByRole('button', { name: 'Saved filters (1)' }).click()

  await signIn('ada')
  await page.goto(address)
  await button(page, 'Delete').click()
  await expect(dialog.getByText('Everyone who uses it will lose it too.')).toBeVisible()
  await page.keyboard.press('Escape')
  await button(page, 'Share').click()
  await dialog.getByRole('button', { name: 'Stop sharing' }).click()
  await expect(dialog.getByText('Only you can see this filter.')).toBeVisible()
  await signIn('mei')
  await page.goto(address)
  await expect(page.getByText('Filter not found')).toBeVisible()
})

test('a query that names something hidden stays hidden', async ({ page }) => {
  const { send, signIn } = await serve(page)
  await send('POST', '/rest/api/3/project', { key: 'HUSH', name: 'Hush' })
  await send('PUT', '/rest/api/3/filter/50000', { name: 'Open bugs', jql: 'project = HUSH', sharePermissions: [{ type: 'loggedin' }] })
  await signIn('mei')
  await open(page, address)
  await expect(page.getByText('You can’t use this filter')).toBeVisible()
  await expect(page.getByText(/HUSH/)).toHaveCount(0)
  await expect(page.getByText(/Showing \d+ of/)).toHaveCount(0)
})

test('an administrator gives a filter to someone else', async ({ page }) => {
  const { send, signIn } = await serve(page)
  await signIn('mei')
  await send('POST', '/rest/api/3/filter', { name: 'Handover', jql: '', sharePermissions: [{ type: 'loggedin' }] })
  await signIn('ada')
  await open(page, '/filters?q=Handover')
  await expect(page.getByText(/Belongs to .*Mei Tanaka/)).toBeVisible()
  await expect(button(page, 'Change owner')).toHaveCount(0)
  await page.getByRole('checkbox', { name: 'Show all shared filters' }).check()
  await button(page, 'Change owner').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Give filter' }).click()
  await expect(dialog.getByLabel('Person', { exact: true })).toBeFocused()
  await dialog.getByLabel('Person', { exact: true }).selectOption('user-ada')
  await dialog.getByRole('button', { name: 'Give filter' }).click()
  await expect(page.getByText('Your filter', { exact: true })).toBeVisible()
})

test('an administrator chooses the columns for everyone', async ({ page }) => {
  const { signIn } = await serve(page)
  await open(page, '/search')
  await button(page, 'Columns').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('checkbox', { name: 'Due date' }).check()
  await dialog.getByRole('button', { name: 'Make default for everyone' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(page).toHaveURL(/\/search$/)
  await signIn('mei')
  await page.goto('/search')
  await button(page, 'Columns').click()
  await expect(dialog.getByRole('checkbox', { name: 'Due date' })).toBeChecked()
  await expect(dialog.getByRole('button', { name: 'Make default for everyone' })).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`shared filters in ${locale}, ${theme} fit and pass accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { send } = await serve(page)
    await send('PUT', '/rest/api/3/filter/50000', { name: 'x'.repeat(200), sharePermissions: [{ type: 'group', group: { name: 'gidora-administrators' } }] })
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, '/filters?q=xxx', locale, theme)
    const row = page.locator('main li')
    await expect(row).toHaveCount(1)
    await check()
    await row.getByRole('button').nth(1).click()
    await expect(page.getByRole('dialog').getByRole('listitem')).toHaveCount(1)
    await check()
    await page.keyboard.press('Escape')
    await row.getByRole('button').nth(2).click()
    await expect(page.getByRole('dialog').getByRole('combobox')).toBeVisible()
    await check()
  })
}
