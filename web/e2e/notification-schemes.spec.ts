import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext } from '@playwright/test'
import { newIssue, open } from './helpers'

const schemes = '/rest/api/3/notificationscheme'
async function newPerson(request: APIRequestContext) {
  const displayName = `Mei ${crypto.randomUUID()}`
  const reply = await request.post('/rest/api/3/user', { data: { displayName, emailAddress: `${crypto.randomUUID()}@example.com`, products: [] } })
  expect(reply.status()).toBe(201)
  return { displayName, accountId: (await reply.json()).accountId as string }
}
async function newScheme(request: APIRequestContext, notifications: object[] = []) {
  const name = `Support ${crypto.randomUUID()}`
  const events = notifications.length ? [{ event: { id: '2' }, notifications }] : []
  const reply = await request.post(schemes, { data: { name, notificationSchemeEvents: events } })
  expect(reply.status(), await reply.text()).toBe(201)
  return { id: (await reply.json()).id as string, name }
}

test('create a scheme, add a recipient, remove another and delete it', async ({ page }) => {
  const name = `Support ${crypto.randomUUID()}`
  const person = await newPerson(page.request)
  await open(page, '/people')
  await page.getByRole('link', { name: 'Notification schemes' }).click()
  await page.getByRole('button', { name: 'Add scheme' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(dialog.getByLabel('Name')).toBeFocused()
  await dialog.getByLabel('Name').fill(name)
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(name)
  // It starts as a copy of the default scheme.
  const event = (title: string) => page.locator('main ul > li').filter({ has: page.locator('p', { hasText: new RegExp(`^${title}$`) }) })
  await expect(event('Issue finished')).toContainText('Watchers')
  await expect(event('Issue edited')).toContainText('Nobody')

  await page.getByRole('button', { name: 'Add recipient' }).click()
  await dialog.getByLabel('Who hears about it').selectOption('User')
  await dialog.getByRole('button', { name: 'Add recipient' }).click()
  await expect(dialog.locator('[aria-invalid=true]')).toBeFocused()
  await dialog.getByLabel('Find by name or email').fill(person.displayName)
  await dialog.getByLabel('Person', { exact: true }).selectOption(person.accountId)
  await dialog.getByRole('button', { name: 'Add recipient' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'at least one event' })).toBeVisible()
  await dialog.getByRole('checkbox', { name: 'Issue edited' }).check()
  await dialog.getByRole('button', { name: 'Add recipient' }).click()
  await expect(event('Issue edited')).toContainText(person.displayName)

  await event('Issue finished').getByRole('button', { name: /^Remove: Issue finished, .*Watchers/ }).click()
  await dialog.getByRole('button', { name: 'Remove recipient' }).click()
  await expect(event('Issue finished')).toContainText('Nobody')
  await page.reload()
  await expect(event('Issue edited')).toContainText(person.displayName)

  await page.goto('/people/notifications')
  const item = page.getByRole('listitem').filter({ hasText: name })
  await item.getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(item).toHaveCount(0)
})

test('a change made meanwhile is not overwritten', async ({ page }) => {
  const { id } = await newScheme(page.request)
  await open(page, `/people/notifications/${id}`)
  await page.getByRole('button', { name: 'Edit name and description' }).click()
  expect((await page.request.put(`${schemes}/${id}`, { data: { description: 'Other' } })).status()).toBe(204)
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Description').fill('Mine')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'changed meanwhile' })).toBeVisible()
  await page.reload()
  await expect(page.getByText('Other', { exact: true })).toBeVisible()
})

test('choose the scheme of a project', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  const { id, name } = await newScheme(page.request, [{ notificationType: 'Reporter' }])
  await open(page, `/projects/${key}`)
  await page.getByRole('button', { name: 'Change notification scheme' }).click()
  const dialog = page.getByRole('dialog', { name: 'Change notification scheme' })
  await dialog.getByRole('combobox').selectOption({ label: name })
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('link', { name })).toBeVisible()
  expect((await (await page.request.get(`/rest/api/3/project/${key}/notificationscheme`)).json()).id).toBe(Number(id))
  await page.goto('/people/notifications')
  const item = page.getByRole('listitem').filter({ hasText: name })
  await expect(item).toContainText('1')
  await expect(item.getByRole('button')).toHaveCount(0)
})

test('tell people about an issue', async ({ page }) => {
  const issue = await newIssue(page.request)
  const person = await newPerson(page.request)
  expect((await page.request.put(`/rest/gidora/1/project/${issue.split('-')[0]}/member/${person.accountId}`)).status()).toBe(204)
  await open(page, `/browse/${issue}`)
  await page.getByRole('button', { name: 'Tell people' }).click()
  const dialog = page.getByRole('dialog', { name: 'Tell people' })
  await dialog.getByRole('button', { name: 'Send message' }).click()
  await expect(dialog.getByText('Choose at least one recipient.')).toBeVisible()
  await expect(dialog.getByText('Enter a message of up to 1,000 characters.')).toBeVisible()
  await dialog.getByLabel('Find people and groups').fill(person.displayName)
  const recipients = dialog.getByLabel('People and groups', { exact: true })
  await expect(recipients.getByRole('option')).toHaveCount(2)
  await recipients.selectOption({ index: 1 })
  await expect(dialog.getByRole('listitem')).toContainText(person.displayName)
  await dialog.getByLabel('Message', { exact: true }).fill('Please look today')
  const request = page.waitForRequest('**/notify')
  await dialog.getByRole('button', { name: 'Send message' }).click()
  expect((await request).postDataJSON()).toEqual({
    textBody: 'Please look today', to: { assignee: false, reporter: false, watchers: false, users: [{ accountId: person.accountId }], groupIds: [] },
  })
  await expect(dialog).toBeHidden()
  await expect(page.getByText('Your message was sent to the recipients who can see this issue.')).toBeVisible()
})

test('the inbox says what happened and quotes a message as text', async ({ page }) => {
  const base = { actor: { accountId: 'x', displayName: 'Mei Tanaka' }, issueId: '1', issueKey: 'DEMO-1', summary: 'It breaks', created: '2026-12-26T10:00:00.000+0000', read: false }
  await page.route((url) => url.pathname === '/rest/gidora/1/notifications', (route) => route.fulfill({ json: { values: [
    { ...base, id: '2', kind: 'message', message: '<b>Please look</b>' }, { ...base, id: '1', kind: 'update', event: 'workLogged' },
  ] } }))
  await open(page, '/notifications')
  await expect(page.getByText('<b>Please look</b>')).toBeVisible()
  await expect(page.locator('main')).toContainText('Mei Tanaka logged work')
})

test('says that a scheme is missing or could not be read', async ({ page }) => {
  await open(page, '/people/notifications/999999')
  await expect(page.getByText('Notification scheme not found')).toBeVisible()
  await page.route(`**${schemes}?*`, (route) => route.fulfill({ status: 500, json: {} }))
  await page.goto('/people/notifications')
  await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add scheme' })).toHaveCount(0)
  await page.unroute(`**${schemes}?*`)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.locator('main').getByRole('listitem').first()).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`notification schemes fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const issue = await newIssue(page.request)
    const person = await newPerson(page.request)
    const { id } = await newScheme(page.request, [{ notificationType: 'User', parameter: person.accountId }, { notificationType: 'Reporter' }])
    const dialog = page.locator('dialog[open]')
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      if (await dialog.count()) expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, '/people/notifications', locale, theme)
    await expect(page.locator('main li').first()).toBeVisible()
    await check()
    await page.goto(`/projects/${issue.split('-')[0]}`)
    const section = page.locator('main section').filter({ has: page.locator('a[href="/people/notifications/1"]') })
    await section.locator('summary').click()
    await expect(section.locator('li').first()).toBeVisible()
    await check()
    await page.goto(`/people/notifications/${id}`)
    await expect(page.locator('main li button').first()).toBeVisible()
    await check()
    await page.locator('main button').first().click()
    await expect(dialog.getByRole('checkbox').first()).toBeVisible()
    await check()
    await page.goto(`/browse/${issue}`)
    const tell = page.getByRole('button', { name: { en: 'Tell people', de: 'Personen benachrichtigen', he: 'שליחת הודעה לאנשים' }[locale], exact: true })
    await tell.click()
    await expect(dialog.getByRole('checkbox').first()).toBeVisible()
    await check()
  })
}
