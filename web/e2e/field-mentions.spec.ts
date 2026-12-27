import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { doc, newIssue, open } from './helpers'

const path = '/rest/api/3/field'
const longText = 'com.atlassian.jira.plugin.system.customfieldtypes:textarea'
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const list = (page: Page) => page.getByRole('listbox', { name: 'People and groups to mention' })
const mention = (id: string, text: string) => ({ type: 'paragraph', content: [{ type: 'mention', attrs: { id, text } }] })
const myself = async (request: APIRequestContext) => (await (await request.get('/rest/api/3/myself')).json()).accountId as string
/** The place that the list next asks about: the issue, or the project of a new one. */
const asked = async (page: Page) => [...new URL((await page.waitForRequest(r => r.url().includes('/user/viewissue/search'))).url()).searchParams.keys()]

/** Adds a long text field for one issue, and deletes it after the test. Fields belong to the whole server. */
async function withField(page: Page, run: (field: { key: string; id: string; name: string }) => Promise<void>) {
  const request = page.request
  const key = await newIssue(request)
  const name = 'Notes ' + key
  const reply = await request.post(path, { data: { name, type: longText } })
  expect(reply.status()).toBe(201)
  const { id } = await reply.json()
  try {
    await run({ key, id, name })
  } finally {
    await request.post(`${path}/${id}/trash`)
    await request.delete(`${path}/${id}`, { maxRedirects: 0 })
  }
}

/** Gives the project a move to Done that asks for the field. */
async function askOnMove(request: APIRequestContext, project: string, field: string) {
  const screens = '/rest/gidora/1/screens'
  const name = crypto.randomUUID()
  const fields = [{ key: field, edit: true, required: true, create: false, page: false }]
  for (let i = 0; i < 5; i++) {
    const { version } = await (await request.get(screens)).json()
    const response = await request.post(screens, { data: { version, action: 'create', name, fields } })
    if (response.status() === 409) continue
    expect(response.status()).toBe(204)
    break
  }
  const screenId = (await (await request.get(screens)).json()).screens.find((s: { name: string }) => s.name === name).id
  const transitions = [
    { id: '0', type: 'INITIAL', name: 'Start', toStatusReference: '1' },
    { id: '42', type: 'GLOBAL', name: 'Ship', toStatusReference: '3', transitionScreen: { ruleKey: 'system:transition-screen', parameters: { screenId } } },
  ]
  const statuses = ['1', '3'].map(statusReference => ({ statusReference }))
  const created = await request.post('/rest/api/3/workflows/create', { data: { workflows: [{ name, transitions, statuses }] } })
  const workflowId = (await created.json()).workflows[0].id
  expect((await request.put('/rest/gidora/1/project/' + project + '/workflow', { data: { workflowId } })).status()).toBe(204)
}

test('someone is mentioned in a long text field with the keyboard', async ({ page }) => {
  await withField(page, async ({ key, id, name }) => {
    await open(page, `/browse/${key}`)
    await button(page, 'Show empty fields').click()
    await button(page, 'Edit: ' + name).click()
    const box = page.getByRole('textbox', { name })
    await expect(box).toHaveAttribute('aria-autocomplete', 'list')
    await box.pressSequentially('Ask @')
    await expect(list(page).getByRole('option').first()).toBeVisible()
    await box.pressSequentially('ada')
    const option = list(page).getByRole('option', { name: 'Ada Bello' })
    await expect(option).toHaveAttribute('aria-selected', 'true')
    await expect(box).toHaveAttribute('aria-activedescendant', (await option.getAttribute('id'))!)
    await expect(page.getByRole('status').filter({ hasText: 'Matches: 1' })).toBeAttached()
    await page.keyboard.press('Enter')
    await expect(list(page)).toHaveCount(0)
    await button(page, 'Save').click()
    await expect(button(page, 'Edit: ' + name)).toBeVisible()
    await expect(page.getByRole('main').locator('[data-mention]')).toHaveText('@Ada Bello')

    const { fields } = await (await page.request.get(`/rest/api/3/issue/${key}`)).json()
    expect(fields[id].content[0].content[1]).toEqual({ type: 'mention', attrs: { id: await myself(page.request), text: '@Ada Bello' } })
  })
})

test('a new issue offers the people of its project, and editing all fields those of the issue', async ({ page }) => {
  await withField(page, async ({ key, name }) => {
    await open(page, `/browse/${key}`)
    await page.getByRole('heading', { name: 'It breaks' }).waitFor()
    await page.getByRole('button', { name: 'Create issue' }).click()
    const dialog = page.getByRole('dialog')
    const more = dialog.getByRole('button', { name: 'More fields' })
    const box = dialog.getByRole('textbox', { name })
    await dialog.getByLabel('Summary').fill('With a mention')
    await more.click()
    let place = asked(page)
    await box.pressSequentially('@ada')
    expect(await place).toContain('projectKey')
    await expect(list(page).getByRole('option', { name: 'Ada Bello' })).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('Enter')
    await expect(box.locator('[data-mention]')).toHaveText('@Ada Bello')
    await dialog.getByRole('button', { name: 'Create', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'With a mention' })).toBeVisible()
    await expect(page.getByRole('main').locator('[data-mention]')).toHaveText('@Ada Bello')

    // Escape closes the list and leaves the dialog open.
    await button(page, 'Edit all').click()
    await more.click()
    await expect(box.locator('[data-mention]')).toHaveText('@Ada Bello')
    place = asked(page)
    await box.pressSequentially('@')
    expect(await place).toContain('issueKey')
    await expect(list(page).getByRole('option').first()).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(list(page)).toBeHidden()
    await expect(box).toBeFocused()
  })
})

test('the dialog of a move offers people in its long text field', async ({ page }) => {
  await withField(page, async ({ key, id, name }) => {
    await askOnMove(page.request, key.split('-')[0]!, id)
    await open(page, `/browse/${key}`)
    const main = page.getByRole('main')
    await main.getByRole('button', { name: 'Edit: Status' }).click()
    await main.getByRole('combobox', { name: 'Status' }).selectOption('42')
    await main.getByRole('button', { name: 'Save', exact: true }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('textbox', { name }).pressSequentially('@ada')
    await expect(list(page).getByRole('option', { name: 'Ada Bello' })).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('Enter')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toBeHidden()
    await expect(main.locator('[data-mention]')).toHaveText('@Ada Bello')

    const { fields } = await (await page.request.get(`/rest/api/3/issue/${key}`)).json()
    expect(fields.status.id).toBe('3')
    expect(fields[id].content[0].content[0]).toEqual({ type: 'mention', attrs: { id: await myself(page.request), text: '@Ada Bello' } })
  })
})

test('a mention in a long text field shows the current name, or the saved one', async ({ page }) => {
  await withField(page, async ({ key, id, name }) => {
    const value = doc(mention(await myself(page.request), '@Old name'), mention('someone-else', '@Hidden person'))
    expect((await page.request.put(`/rest/api/3/issue/${key}`, { data: { fields: { [id]: value } } })).status()).toBe(204)
    await open(page, `/browse/${key}`)
    await expect(page.getByRole('main').locator('[data-mention]')).toHaveText(['@Ada Bello', '@Hidden person'])
    await button(page, 'Edit: ' + name).click()
    await expect(page.getByRole('textbox', { name }).locator('[data-mention]')).toHaveText(['@Ada Bello', '@Hidden person'])
  })
})

for (const [locale, theme] of [['en', 'dark'], ['he', 'light']] as const) {
  test(`the list in a long text field fits and passes accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    await withField(page, async ({ key, name }) => {
      await open(page, `/browse/${key}`, locale, theme)
      await page.getByRole('button', { name: locale === 'en' ? 'Show empty fields' : 'הצגת שדות ריקים' }).click()
      await page.getByRole('button', { name: new RegExp(': ' + name) }).click()
      await page.locator('[contenteditable=true]').pressSequentially('@')
      await expect(page.getByRole('listbox').getByRole('option').first()).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    })
  })
}
