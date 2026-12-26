import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const projects = '/rest/api/3/project'

/** Creates a project with an issue, deletes it and returns its key. */
async function deletedProject(request: APIRequestContext) {
  const key = (await newIssue(request)).split('-')[0]!
  expect((await request.delete(`${projects}/${key}`)).status()).toBe(204)
  return key
}
const row = (page: Page, key: string) => page.locator('main').getByRole('listitem').filter({ hasText: key })

test('an administrator restores a deleted project', async ({ page }) => {
  const key = await deletedProject(page.request)
  await open(page, '/projects')
  await page.getByRole('link', { name: 'Deleted projects' }).click()
  await expect(page).toHaveTitle('Deleted projects · Gidora')
  await expect(row(page, key)).toContainText(/Deleted: .+, by .*Ada Bello/)
  await row(page, key).getByRole('button', { name: 'Restore' }).click()
  const dialog = page.getByRole('dialog', { name: 'Restore project' })
  await expect(dialog.getByRole('textbox')).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Restore' }).click()
  await expect(page.locator('#restored')).toContainText('Demo shop')
  await expect(row(page, key)).toHaveCount(0)
  const link = page.getByRole('link', { name: 'Open the project' })
  await expect(link).toBeFocused()
  await link.click()
  await expect(page).toHaveURL(`/projects/${key}`)
  await page.goto(`/browse/${key}-1`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('It breaks')
})

test('a taken key asks for another one', async ({ page }) => {
  const key = await deletedProject(page.request)
  expect((await page.request.post(projects, { data: { key, name: 'Rival' } })).status()).toBe(201)
  await open(page, '/deleted-projects')
  await row(page, key).getByRole('button', { name: 'Restore' }).click()
  const dialog = page.getByRole('dialog', { name: 'Restore project' })
  const restore = dialog.getByRole('button', { name: 'Restore' })
  await restore.click()
  const field = dialog.getByLabel('Key')
  await expect(field).toBeFocused()
  await expect(field).toHaveAccessibleDescription(/Another project uses this key/)
  await field.fill('1')
  await restore.click()
  await expect(field).toHaveAccessibleDescription(/starting with a letter/)
  await field.fill(key.replace(/^T/, 'n'))
  await restore.click()
  await expect(page.locator('#restored')).toContainText(`former keys: ${key}`)
  await page.getByRole('link', { name: 'Open the project' }).click()
  await expect(page).toHaveURL(`/projects/N${key.slice(1)}`)
})

test('deleting for good needs the key', async ({ page }) => {
  const key = await deletedProject(page.request)
  await open(page, '/deleted-projects')
  await row(page, key).getByRole('button', { name: 'Delete permanently' }).click()
  const dialog = page.getByRole('dialog', { name: 'Delete project permanently' })
  await expect(dialog).toContainText('issues, comments and files')
  await dialog.getByRole('button', { name: 'Delete permanently' }).click()
  const field = dialog.getByLabel('Type the project key to confirm')
  await expect(field).toBeFocused()
  await expect(field).toHaveAccessibleDescription(/exactly as shown/)
  await field.fill(key)
  await dialog.getByRole('button', { name: 'Delete permanently' }).click()
  await expect(dialog).toBeHidden()
  await expect(row(page, key)).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  const list = await (await page.request.get(`${projects}/search?status=deleted&query=${key}`)).json()
  expect(list.total).toBe(0)
})

test('says which deleted project keeps a permission scheme', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  const name = `Scheme ${key}`
  const { id } = await (await page.request.post('/rest/api/3/permissionscheme', { data: { name } })).json()
  expect((await page.request.put(`${projects}/${key}/permissionscheme`, { data: { id } })).ok()).toBe(true)
  expect((await page.request.delete(`${projects}/${key}`)).status()).toBe(204)
  await open(page, '/people/permissions')
  await page.getByRole('listitem').filter({ hasText: name }).getByRole('button', { name: 'Delete' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: key })).toContainText('Deleted projects still use this')
  await dialog.getByRole('link', { name: 'Deleted projects' }).click()
  await expect(row(page, key)).toBeVisible()
})

test('a failure and an unfinished import say so', async ({ page }) => {
  const key = await deletedProject(page.request)
  await page.route('**/project/search**', (route) => route.abort())
  await open(page, '/deleted-projects')
  await expect(page.getByText('Something went wrong')).toBeVisible()
  await page.unroute('**/project/search**')
  await page.getByRole('button', { name: 'Try again' }).click()
  await page.route('**/restore', (route) => route.fulfill({ status: 409, json: { errorMessages: [], errors: { import: 'Not finished.' } } }))
  await row(page, key).getByRole('button', { name: 'Restore' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Restore' }).click()
  await expect(dialog).toContainText('didn’t finish')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`deleted projects fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = await deletedProject(page.request)
    await page.route('**/restore', (route) => route.fulfill({ json: {
      id: '1', key, lostKeys: ['FIRST', 'SECOND'], leftBacklog: 2, statuses: [{ from: 'Datenschutz'.repeat(12), to: 'To Do', issues: 3 }],
    } }))
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, '/deleted-projects', locale, theme)
    await expect(row(page, key)).toBeVisible()
    await check()
    const dialog = page.getByRole('dialog')
    await row(page, key).getByRole('button').last().click()
    await expect(dialog.getByRole('textbox')).toBeFocused()
    expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    await check()
    await page.keyboard.press('Escape')
    await row(page, key).getByRole('button').first().click()
    await dialog.locator('button[type=submit]').click()
    await expect(page.locator('#restored')).toContainText('SECOND')
    await check()
  })
}
