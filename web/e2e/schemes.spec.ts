import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext } from '@playwright/test'
import { newIssue, open } from './helpers'

const schemes = '/rest/api/3/permissionscheme'
async function newScheme(request: APIRequestContext, permissions: object[] = []) {
  const reply = await request.post(schemes, { data: { name: `Support ${crypto.randomUUID()}`, permissions } })
  expect(reply.status(), await reply.text()).toBe(201)
  return await reply.json() as { id: number; name: string }
}
async function newPerson(request: APIRequestContext) {
  const displayName = `Mei ${crypto.randomUUID()}`
  const reply = await request.post('/rest/api/3/user', { data: { displayName, emailAddress: `${crypto.randomUUID()}@example.com`, products: [] } })
  expect(reply.status()).toBe(201)
  return { displayName, accountId: (await reply.json()).accountId as string }
}

test('create a scheme, give permissions, take one away and delete it', async ({ page }) => {
  const name = `Support ${crypto.randomUUID()}`
  const person = await newPerson(page.request)
  await open(page, '/people')
  await page.getByRole('link', { name: 'Permission schemes' }).click()
  await page.getByRole('button', { name: 'Add scheme' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(dialog.getByLabel('Name')).toBeFocused()
  await dialog.getByLabel('Name').fill(name)
  await dialog.getByLabel('Copy from').selectOption('')
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(name)
  const row = page.getByRole('listitem').filter({ has: page.getByText('Edit issues', { exact: true }) })
  await expect(row).toContainText('Administrator')
  await expect(row.getByRole('button')).toHaveCount(0)

  // The reporter of an issue can edit it, but not see the project because of it.
  await page.getByRole('button', { name: 'Give permissions' }).click()
  await dialog.getByLabel('Who gets them').selectOption('reporter')
  await expect(dialog.getByRole('checkbox', { name: 'Browse projects' })).toBeDisabled()
  await dialog.getByRole('button', { name: 'Give permissions' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'at least one' })).toBeVisible()
  await dialog.getByRole('checkbox', { name: 'Edit issues' }).check()
  await dialog.getByRole('button', { name: 'Give permissions' }).click()
  await expect(row).toContainText('The reporter')

  await page.getByRole('button', { name: 'Give permissions' }).click()
  await dialog.getByLabel('Who gets them').selectOption('user')
  await dialog.getByLabel('Find by name or email').fill(person.displayName)
  await dialog.getByLabel('Person', { exact: true }).selectOption(person.accountId)
  await dialog.getByRole('checkbox', { name: 'Edit issues' }).check()
  await dialog.getByRole('button', { name: 'Give permissions' }).click()
  await expect(row).toContainText(person.displayName)

  await row.getByRole('button', { name: /Take away: Edit issues, .*The reporter/ }).click()
  await dialog.getByRole('button', { name: 'Take away permission' }).click()
  await expect(row).not.toContainText('The reporter')
  await page.reload()
  await expect(row).toContainText(person.displayName)

  await page.goto('/people/permissions')
  const item = page.getByRole('listitem').filter({ hasText: name })
  await item.getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(item).toHaveCount(0)
})

test('a change made meanwhile is not overwritten', async ({ page }) => {
  const { id, name } = await newScheme(page.request)
  await open(page, `/people/permissions/${id}`)
  await page.getByRole('button', { name: 'Edit name and description' }).click()
  expect((await page.request.put(`${schemes}/${id}`, { data: { name, description: 'Other' } })).ok()).toBe(true)
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Description').fill('Mine')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'changed meanwhile' })).toBeVisible()
  await page.reload()
  await expect(page.locator('main').getByText('Other', { exact: true })).toBeVisible()
})

test('a project uses another scheme and says why someone has a permission', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  const person = await newPerson(page.request)
  const holder = { type: 'user', value: person.accountId }
  const { name } = await newScheme(page.request, ['BROWSE_PROJECTS', 'ADD_COMMENTS'].map((permission) => ({ permission, holder })))
  await open(page, `/projects/${key}`)
  const main = page.locator('main')
  const ask = async () => {
    const form = main.locator('#access')
    await form.getByLabel('Find by name or email').fill(person.displayName)
    await form.getByLabel('Person', { exact: true }).selectOption(person.accountId)
    await main.getByRole('button', { name: 'Show permissions' }).click()
  }
  await ask()
  await expect(main.getByText('This person has no permissions here.')).toBeVisible()

  await page.getByRole('button', { name: 'Change scheme' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Permission scheme').selectOption({ label: name })
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(main.getByRole('link', { name })).toBeVisible()
  await ask()
  await expect(main.getByRole('definition')).toHaveText(['Granted by name', 'Granted by name'])
  await main.getByText('Who has which permission').click()
  const comments = main.getByRole('listitem').filter({ has: page.getByText('Add comments', { exact: true }) })
  await expect(comments).toContainText(person.displayName)
  await expect(comments.getByRole('button')).toHaveCount(0)

  // It can't be deleted while a project uses it.
  await page.goto('/people/permissions')
  const item = page.getByRole('listitem').filter({ hasText: name })
  await expect(item).toContainText('Projects using this scheme: 1')
  await expect(item.getByRole('button', { name: 'Delete' })).toHaveCount(0)
})

test('a missing scheme and a failure say so', async ({ page }) => {
  await open(page, '/people/permissions/999999999')
  await expect(page.getByText('Permission scheme not found')).toBeVisible()
  await page.route('**/rest/api/3/permissionscheme', (route) => route.abort())
  await page.goto('/people/permissions')
  await expect(page.getByText('Something went wrong')).toBeVisible()
  await page.unroute('**/rest/api/3/permissionscheme')
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.locator('main').getByRole('listitem').first()).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`permission schemes fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = (await newIssue(page.request)).split('-')[0]
    const person = await newPerson(page.request)
    const { id } = await newScheme(page.request, [
      { permission: 'EDIT_ISSUES', holder: { type: 'user', value: person.accountId } }, { permission: 'EDIT_ISSUES', holder: { type: 'reporter' } },
    ])
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, '/people/permissions', locale, theme)
    await expect(page.locator('main li').first()).toBeVisible()
    await check()
    await page.goto(`/projects/${key}`)
    // The project has another list like this, and either can load first.
    const who = page.locator('main details').filter({ hasText: { en: 'Who has which permission', de: 'Wer welche Berechtigung hat', he: 'למי יש איזו הרשאה' }[locale] })
    await who.locator('summary').click()
    await expect(who.locator('li').first()).toBeVisible()
    await check()
    await page.goto(`/people/permissions/${id}`)
    await expect(page.locator('main li button').first()).toBeVisible()
    await check()
    await page.locator('main button').first().click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('checkbox').first()).toBeVisible()
    expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    await check()
  })
}
