import { expect, test, type Browser, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { checkPage, choose, doc, newIssue, open, paragraph, searchOptions } from './helpers'

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const readers = (page: Page) => page.getByRole('combobox', { name: 'Who can read it' })
const comments = (page: Page) => page.locator('[data-comment]')
const limited = { type: 'role', value: 'Administrator' }

/** Opens the issue as another member of its project, who isn't an administrator. */
async function asMember(browser: Browser, admin: Page, key: string) {
  const email = crypto.randomUUID() + '@example.com'
  const password = crypto.randomUUID()
  const made = await admin.request.post('/rest/gidora/1/people', { data: { name: 'Mei Tanaka', email, administrator: false } })
  expect(made.status()).toBe(200)
  const { token } = await made.json()
  const context = await browser.newContext({ baseURL: new URL(admin.url()).origin, storageState: { cookies: [], origins: [] } })
  const page = await context.newPage()
  expect((await page.request.post('/rest/gidora/1/password', { data: { token, password } })).status()).toBe(204)
  expect((await page.request.post('/rest/gidora/1/session', { data: { email, password } })).status()).toBe(200)
  const { accountId } = await (await page.request.get('/rest/api/3/myself')).json()
  expect((await admin.request.put(`/rest/gidora/1/project/${key.split('-')[0]}/member/${accountId}?role=Member`)).status()).toBe(204)
  await open(page, '/browse/' + key)
  return page
}

test('a comment for a role stays hidden from others until it is opened', async ({ page, browser }) => {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key)
  await button(page, 'Add comment').click()
  await page.getByRole('textbox', { name: 'Comment' }).fill('Only for us')
  await expect(readers(page)).toHaveValue('Everyone who can see the issue')
  await choose(readers(page), 'Role: \u2068Administrator\u2069')
  await expect(readers(page)).toHaveAccessibleDescription('You and server administrators can read it too.')
  await button(page, 'Add comment').click()
  await expect(comments(page)).toContainText('Only for us')
  await expect(comments(page)).toContainText(/Only for the role .*Administrator/)

  const other = await asMember(browser, page, key)
  await expect(other.getByText('No comments yet')).toBeVisible()
  await expect(comments(other)).toHaveCount(0)

  // The next comment is for everyone again.
  await button(page, 'Add comment').click()
  await expect(readers(page)).toHaveValue('Everyone who can see the issue')
  await button(page, 'Cancel').click()

  // Editing the text alone keeps the limit.
  await button(page, 'Edit comment').click()
  await expect(readers(page)).toHaveAttribute('data-value', 'role/Administrator')
  await page.getByRole('textbox', { name: 'Comment' }).fill('Still only for us')
  await button(page, 'Save').click()
  await expect(comments(page)).toContainText('Still only for us')
  await expect(comments(page)).toContainText('Only for the role')
  await other.reload()
  await expect(other.getByText('No comments yet')).toBeVisible()

  await button(page, 'Edit comment').click()
  await choose(readers(page), 'Everyone who can see the issue')
  await expect(readers(page)).toHaveAccessibleDescription('Everyone who can see the issue will be able to read this comment.')
  await button(page, 'Save').click()
  await expect(comments(page)).not.toContainText('Only for the role')
  await other.reload()
  await expect(comments(other)).toContainText('Still only for us')
  await other.context().close()
})

test('a role that is refused keeps the text', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key)
  await button(page, 'Add comment').click()
  await page.getByRole('textbox', { name: 'Comment' }).fill('Please keep me')
  await choose(readers(page), 'Administrator', { value: 'role/Administrator' })
  await page.route('**/comment', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 400, json: { errors: { visibility: 'Refused' } } }) : route.continue()))
  await button(page, 'Add comment').click()
  await expect(readers(page)).toHaveAttribute('aria-invalid', 'true')
  await expect(readers(page)).toBeFocused()
  await expect(page.getByRole('textbox', { name: 'Comment' })).toContainText('Please keep me')
  await expect(comments(page)).toHaveCount(0)
})

test('a move can add a comment for a role', async ({ page, browser }) => {
  const key = await newIssue(page.request)
  const name = crypto.randomUUID()
  const screens = '/rest/gidora/1/screens'
  for (let i = 0; i < 5; i++) {
    const { version } = await (await page.request.get(screens)).json()
    const fields = [{ key: 'comment', edit: true, required: false, create: false, page: false }]
    const response = await page.request.post(screens, { data: { version, action: 'create', name, fields } })
    if (response.status() === 409) continue
    expect(response.status()).toBe(204)
    break
  }
  const screenId = (await (await page.request.get(screens)).json()).screens.find((s: { name: string }) => s.name === name).id
  const transitions = [
    { id: '0', type: 'INITIAL', name: 'Start', toStatusReference: '1' },
    { id: '42', type: 'GLOBAL', name: 'Close', toStatusReference: '3', transitionScreen: { ruleKey: 'system:transition-screen', parameters: { screenId } } },
  ]
  const statuses = ['1', '3'].map((statusReference) => ({ statusReference }))
  const created = await page.request.post('/rest/api/3/workflows/create', { data: { workflows: [{ name, transitions, statuses }] } })
  const workflowId = (await created.json()).workflows[0].id
  expect((await page.request.put(`/rest/gidora/1/project/${key.split('-')[0]}/workflow`, { data: { workflowId } })).status()).toBe(204)

  await open(page, '/browse/' + key)
  const main = page.getByRole('main')
  await main.getByRole('button', { name: 'Edit: Status' }).click()
  await main.getByRole('combobox', { name: 'Status' }).selectOption('42')
  await main.getByRole('button', { name: 'Save', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Comment').fill('Closed for a reason')
  await expect(dialog.getByLabel('Who can read it')).toHaveValue('Everyone who can see the issue')
  await choose(dialog.getByLabel('Who can read it'), 'Administrator', { value: 'role/Administrator' })
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(comments(page)).toContainText('Closed for a reason')
  await expect(comments(page)).toContainText('Only for the role')
  const other = await asMember(browser, page, key)
  await expect(other.getByText('No comments yet')).toBeVisible()
  await other.context().close()
})

for (const [locale, theme, t] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test('limited comments fit and are accessible in ' + locale, async ({ page }) => {
    const key = await newIssue(page.request)
    const data = { body: doc(paragraph('Quiet')), visibility: limited }
    expect((await page.request.post(`/rest/api/3/issue/${key}/comment`, { data })).status()).toBe(201)
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/browse/' + key, locale, theme)
    await expect(page.locator('[data-limited]')).toBeVisible()
    await button(page, t['comment.edit']).click()
    const box = page.getByRole('combobox', { name: t['comment.readers'] })
    await expect(box).toHaveAttribute('data-value', 'role/Administrator')
    await box.click()
    await expect(searchOptions(box).nth(2)).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}
