import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { answerWith, open } from './helpers'

// Each test has a server of its own. Rule 1 is on, and rule 2 was stopped. Both are Ada's.
let server: ReturnType<typeof createMockServer>
test.beforeEach(({ page }) => answerWith(page, server = createMockServer()))

const rules = '/projects/DEMO/rules'
const api = '/rest/gidora/1/project/DEMO/rule'
const main = (page: Page) => page.getByRole('main')
const button = (page: Page, name: string) => main(page).getByRole('button', { name, exact: true })
const title = (page: Page, name: string) => page.getByRole('heading', { level: 1, name })
const send = (method: string, path: string, body?: object) => server(new Request('http://localhost' + path, { method, body: body && JSON.stringify(body) }))
const sent = (page: Page, method: string) => page.waitForRequest((r) => r.method() === method && r.url().includes(api))
const signIn = async (name: string) => expect((await send('POST', '/rest/gidora/1/session', { email: `${name}@example.com`, password: 'any' })).status).toBe(200)

/** Changes what the server says about a rule. */
async function pretend(page: Page, id: string, more: object) {
  await page.route(`**${api}/${id}`, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback()
    await route.fulfill({ json: { ...(await (await send('GET', `${api}/${id}`)).json()), ...more } })
  })
}
const byMei = { person: { accountId: 'user-mei', displayName: 'Mei Tanaka', active: true } }

test('adds a rule, tries it and turns it on', async ({ page }) => {
  await open(page, '/projects/DEMO')
  await main(page).getByRole('link', { name: 'Automation rules' }).click()
  await expect(main(page).getByRole('listitem')).toHaveCount(2)
  await button(page, 'Add rule').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('The rule acts for you.')).toBeVisible()
  await expect(dialog.getByText('It starts turned off')).toBeVisible()
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  await expect(dialog.getByLabel('Name *')).toBeFocused()
  await expect(dialog.getByText('Add at least one action.')).toBeVisible()
  await dialog.getByLabel('Name *').fill('Say hello')
  await dialog.getByLabel('When *').selectOption({ label: 'An issue is created' })
  await dialog.getByLabel('JQL query').fill('project = DEMO')

  const actions = dialog.getByRole('group', { name: 'What the rule does' })
  await expect(actions.getByLabel('New action').getByRole('option', { name: 'whoever makes the move' })).toHaveCount(0)
  await actions.getByLabel('New action').selectOption({ label: 'Add a comment' })
  await actions.getByLabel('Comment', { exact: true }).fill('Hello!')
  await save.click()
  await expect(actions.getByLabel('New action')).toBeFocused() // It isn't in the list yet.
  await actions.getByRole('button', { name: 'Add action' }).click()
  await actions.getByLabel('New action').selectOption({ label: 'Assign to a person' })
  await actions.getByLabel('Person', { exact: true }).selectOption({ label: 'Mei Tanaka' })
  await actions.getByRole('button', { name: 'Add action' }).click()
  await expect(actions.getByRole('listitem')).toHaveCount(2)

  // The order, by keyboard.
  await actions.getByRole('listitem').nth(1).getByRole('button').first().focus()
  await page.keyboard.press('Enter')
  await expect(actions.getByRole('listitem').first()).toContainText('Mei Tanaka')

  const request = sent(page, 'POST')
  await save.click()
  expect((await request).postDataJSON()).toEqual({
    name: 'Say hello', event: 'created', jql: 'project = DEMO', active: false,
    actions: [
      { ruleKey: 'system:change-assignee', parameters: { type: 'to-selected-user', accountId: 'user-mei' } },
      { ruleKey: 'gidora:comment', parameters: { text: 'Hello!' } },
    ],
  })
  await expect(title(page, 'Say hello')).toBeVisible()
  await expect(main(page).getByText('The rule is off.')).toBeVisible()

  await button(page, 'Try').click()
  await expect(main(page).getByLabel('Issue *')).toBeFocused()
  await main(page).getByLabel('Find by key or summary').fill('DEMO-1')
  await expect(main(page).getByLabel('Issue *')).toHaveValue('DEMO-1')
  await button(page, 'Try').click()
  await expect(main(page).getByText('New comments: 1')).toBeVisible()

  const on = sent(page, 'PUT')
  await button(page, 'Turn on').click()
  expect((await on).postDataJSON()).toEqual({ version: 1, active: true })
  await expect(main(page).getByText('The rule is on.')).toBeVisible()
  await expect(button(page, 'Turn off')).toBeFocused()
  await expect(main(page).getByText('New comments: 1')).toHaveCount(0) // It was about the version before.
})

test('a trial says when nothing fits and which action would fail', async ({ page }) => {
  await open(page, rules + '/1')
  const attempt = async (answer: object) => {
    await page.route(`**${api}/1/try`, (route) => route.fulfill({ json: { matches: false, changes: [], comments: 0, ...answer } }), { times: 1 })
    await button(page, 'Try').click()
  }
  await main(page).getByLabel('Find by key or summary').fill('DEMO-2')
  await expect(main(page).getByLabel('Issue *')).toHaveValue('DEMO-2')
  await attempt({})
  await expect(main(page).getByText('The issue doesn’t match the condition.')).toBeVisible()
  await attempt({ matches: true })
  await expect(main(page).getByText('the rule would change nothing')).toBeVisible()
  await attempt({ matches: true, action: 2, problem: 'No move leads to this status.' })
  await expect(main(page).getByText('action 2 would fail')).toBeVisible()
  await expect(main(page).locator('[lang=en]').filter({ hasText: 'No move leads to this status.' })).toBeVisible()
  await page.route(`**${api}/1/try`, (route) => route.abort(), { times: 1 })
  await button(page, 'Try').click()
  await expect(main(page).getByRole('alert').filter({ hasText: 'could not be tried' })).toBeVisible()
})

test('sends only what was changed', async ({ page }) => {
  await open(page, rules + '/1')
  await button(page, 'Edit rule').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('Your changes count as soon as you save.')).toBeVisible()
  await dialog.getByLabel('Name *').fill('Urgent')
  const request = sent(page, 'PUT')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  expect((await request).postDataJSON()).toEqual({ version: 1, name: 'Urgent' })
  await expect(title(page, 'Urgent')).toBeVisible()
  await expect(button(page, 'Edit rule')).toBeFocused()
})

test('a field that is gone has to be chosen again', async ({ page }) => {
  await open(page, rules + '/2')
  await expect(main(page).getByText('no longer available')).toBeVisible()
  await button(page, 'Edit rule').click()
  const actions = page.getByRole('dialog').getByRole('group', { name: 'What the rule does' })
  await actions.getByRole('button', { name: /^Change action/ }).click()
  await expect(actions.getByLabel('Status', { exact: true })).toHaveValue('')
  await actions.getByLabel('Status', { exact: true }).selectOption({ label: 'In Progress' })
  await actions.getByRole('button', { name: 'Update action', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true }).click()
  await expect(main(page).getByText('The rule is off.')).toBeVisible()
  // Invisible marks around the name keep its direction.
  await expect(main(page).getByText(/^Move to .In Progress.$/)).toBeVisible()
})

test('when someone else saved the rule, nothing typed is lost', async ({ page }) => {
  await open(page, rules + '/1')
  await button(page, 'Edit rule').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name *').fill('My name')
  expect((await send('PUT', api + '/1', { version: 1, name: 'Their name', event: 'moved' })).status).toBe(200)
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  await expect(dialog.getByText('Someone else saved this rule meanwhile.')).toBeVisible()
  await expect(dialog.getByRole('definition')).toHaveText('Their name')
  await expect(dialog.getByLabel('Name *')).toHaveValue('My name')
  await expect(dialog.getByLabel('When *')).toHaveValue('moved')
  const request = sent(page, 'PUT')
  await save.click()
  expect((await request).postDataJSON()).toEqual({ version: 2, name: 'My name' })
  await expect(title(page, 'My name')).toBeVisible()
})

test('when the rule is gone or saving fails, the text stays', async ({ page }) => {
  await open(page, rules + '/1')
  await button(page, 'Edit rule').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name *').fill('My name')
  await page.route(`**${api}/1`, (route) => route.abort(), { times: 1 })
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  await expect(dialog.getByText('This could not be saved. Try again.')).toBeVisible()
  expect((await send('DELETE', api + '/1')).status).toBe(204)
  await save.click()
  await expect(dialog.getByText('no longer available to you')).toBeVisible()
  await expect(dialog.getByLabel('Name *')).toHaveValue('My name')
  await page.keyboard.press('Escape')
  await dialog.getByRole('button', { name: 'Keep editing' }).click()
  await expect(dialog.getByLabel('Name *')).toHaveValue('My name')
})

test('taking over someone else’s rule is asked first', async ({ page }) => {
  await pretend(page, '1', { ...byMei, active: false })
  await open(page, rules + '/1')
  await button(page, 'Edit rule').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('If you save it, you take it over')).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
  const changes: string[] = []
  page.on('request', (r) => { if (r.method() === 'PUT') changes.push(r.url()) })
  await button(page, 'Turn on').click()
  await expect(dialog.getByText('After this it acts for you')).toBeVisible()
  expect(changes).toEqual([])
  const request = sent(page, 'PUT')
  await dialog.getByRole('button', { name: 'Take over', exact: true }).click()
  expect((await request).postDataJSON()).toEqual({ version: 1, active: true })
  await expect(main(page).getByText('The rule is on.')).toBeVisible()
  await expect(button(page, 'Take over')).toHaveCount(0)
})

test('a hidden condition is replaced only on purpose', async ({ page }) => {
  await pretend(page, '1', { ...byMei, jql: undefined, jqlHidden: true })
  await open(page, rules + '/1')
  await expect(main(page).getByText('The condition names something that you can’t see')).toBeVisible()
  await expect(button(page, 'Turn off')).toBeVisible()
  await expect(button(page, 'Take over')).toHaveCount(0)
  await expect(button(page, 'Try')).toHaveCount(0)
  await button(page, 'Edit rule').click()
  const dialog = page.getByRole('dialog')
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  await expect(dialog.getByLabel('JQL query')).toBeFocused()
  await expect(dialog.getByText('Write a condition, or choose')).toBeVisible()
  await dialog.getByRole('checkbox', { name: 'act on every issue' }).check()
  const request = sent(page, 'PUT')
  await save.click()
  expect((await request).postDataJSON()).toEqual({ version: 1, jql: '' })
})

for (const [stopped, problem, text] of [
  ['account', undefined, 'the account of Mei Tanaka is no longer active'],
  ['access', undefined, 'Mei Tanaka no longer has access'],
  ['permission', 'EDIT_ISSUES', 'no longer has this permission: Edit issues'],
  ['invalidQuery', 'There is no field “team”.', 'its condition no longer works'],
  ['failing', undefined, 'it failed many times in a row'],
] as const) {
  test(`says why a rule was stopped: ${stopped}`, async ({ page }) => {
    await pretend(page, '1', { ...byMei, active: false, stopped, problem })
    await open(page, rules + '/1')
    // Names in a sentence have invisible marks around them.
    await expect.poll(async () => (await main(page).innerText()).replace(/[\u2066-\u2069]/g, '')).toContain(text)
    await expect(main(page).locator('[lang=en]').filter({ hasText: 'There is no field' })).toHaveCount(stopped === 'invalidQuery' ? 1 : 0)
    await expect(main(page).getByText('EDIT_ISSUES')).toHaveCount(0)
  })
}

test('the log links to issues, shows more and keeps no count', async ({ page }) => {
  const runs = Array.from({ length: 30 }, (_, n) => ({ id: String(100 - n), time: '2026-12-01T10:00:00.000+0000', issue: { id: '1', key: `DEMO-${n + 1}` }, ...(n === 1 && { action: 2, problem: 'Not allowed.' }) }))
  await page.route(`**${api}/1/runs*`, (route) => {
    const startAt = Number(new URL(route.request().url()).searchParams.get('startAt') ?? 0)
    // A new run pushed the others down by one.
    const values = startAt ? runs.slice(startAt - 1) : runs.slice(0, 20)
    return route.fulfill({ json: { values, startAt, maxResults: 20, total: 30, isLast: startAt > 0 } })
  })
  await open(page, rules + '/1')
  const log = main(page).locator('section').filter({ has: page.getByRole('heading', { name: 'What the rule did' }) })
  await expect(log.getByRole('listitem')).toHaveCount(20)
  await expect(log.getByRole('listitem').nth(1)).toContainText('Action 2 failed')
  await expect(log.getByRole('listitem').nth(1)).toContainText('Not allowed.')
  await expect(log).not.toContainText('30')
  await log.getByRole('button', { name: 'Show more' }).click()
  await expect(log.getByRole('listitem')).toHaveCount(30)
  await log.getByRole('link', { name: 'DEMO-1', exact: true }).click()
  await expect(page).toHaveURL(/\/browse\/DEMO-1$/)
})

test('an empty log says nothing about hidden issues', async ({ page }) => {
  await open(page, rules + '/2')
  await expect(main(page).getByText('for issues that you can see')).toBeVisible()
  await expect(main(page).getByText('There is nothing to show.')).toBeVisible()
})

test('turns off and deletes a rule', async ({ page }) => {
  await open(page, rules + '/1')
  const request = sent(page, 'PUT')
  await button(page, 'Turn off').click()
  expect((await request).postDataJSON()).toEqual({ version: 1, active: false })
  await expect(main(page).getByText('The rule is off.')).toBeVisible()
  await button(page, 'Delete').click()
  await expect(page.getByRole('dialog')).toContainText('Urgent issues go to Mei')
  await page.getByRole('dialog').getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(page).toHaveURL(/\/rules$/)
  await expect(main(page).getByRole('listitem')).toHaveCount(1)
})

test('only administrators of the project get in', async ({ page }) => {
  await signIn('mei')
  await open(page, '/projects/DEMO')
  await expect(main(page).getByRole('link', { name: 'Components' })).toBeVisible()
  await expect(main(page).getByRole('link', { name: 'Automation rules' })).toHaveCount(0)
  for (const path of [rules, rules + '/1']) {
    await page.goto(path)
    await expect(main(page).getByText('Only people who administer this project can see its rules.')).toBeVisible()
    await expect(page.getByText('Urgent issues go to Mei')).toHaveCount(0)
  }
})

test('says when something is missing or can’t be loaded', async ({ page }) => {
  await open(page, '/projects/NOPE/rules')
  await expect(main(page).getByText('Project not found')).toBeVisible()
  await page.goto(rules + '/999')
  await expect(main(page).getByText('Rule not found')).toBeVisible()
  await page.route(`**${api}`, (route) => route.abort(), { times: 1 })
  await page.goto(rules)
  await button(page, 'Try again').click()
  await expect(main(page).getByRole('listitem')).toHaveCount(2)

  // The dialog keeps what was typed while the choices are missing.
  await page.route('**/rule-fields', (route) => route.abort(), { times: 1 })
  await button(page, 'Add rule').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name *').fill('Typed')
  await dialog.getByRole('button', { name: 'Try again' }).click()
  await expect(dialog.getByLabel('New action')).toBeVisible()
  await expect(dialog.getByLabel('Name *')).toHaveValue('Typed')
})

for (const [locale, theme, text] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test(`pages for rules in ${locale}, ${theme}: fit the window and pass accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 700 })
    const long = 'Datenschutzgrundverordnungskonforme'.repeat(2)
    expect((await send('PUT', api + '/1', { version: 1, name: long, jql: `summary ~ "${long}"` })).status).toBe(200)
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, rules, locale, theme)
    await expect(main(page).getByRole('listitem')).toHaveCount(2)
    await check()
    await page.goto(rules + '/1')
    await expect(title(page, long)).toBeVisible()
    await main(page).getByLabel(text['links.find']).fill('DEMO-1')
    await expect(main(page).getByLabel(text['issue.title'] + ' *')).toHaveValue('DEMO-1')
    await button(page, text['automation.tryNow']).click()
    await expect(main(page).getByText(text['automation.noMatch'])).toBeVisible()
    await check()
    await button(page, text['automation.edit']).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(text['actions.new']).selectOption('move')
    await expect(dialog.getByLabel(text['issue.status'], { exact: true })).toBeVisible()
    expect(await dialog.evaluate((el) => [el, ...el.querySelectorAll('div')].every((x) => x.scrollWidth <= x.clientWidth))).toBe(true)
    await check()
  })
}
