import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { newIssue, open } from './helpers'

const messages = { en, de, he }
const rule = (parameters: object) => ({ ruleKey: 'system:restrict-issue-transition', parameters })

/** Adds a workflow in which these conditions decide who can make Ship, the move to Done. */
async function workflow(request: APIRequestContext, conditions: object) {
  const reply = await request.post('/rest/api/3/workflows/create', { data: { workflows: [{
    name: crypto.randomUUID(), statuses: ['1', '2', '3'].map((statusReference) => ({ statusReference })),
    transitions: [
      { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: '1' },
      { id: '42', name: 'Begin', type: 'GLOBAL', toStatusReference: '2' },
      { id: '43', name: 'Ship', type: 'GLOBAL', toStatusReference: '3', conditions },
    ],
  }] } })
  expect(reply.status(), await reply.text()).toBe(200)
  return (await reply.json()).workflows[0].id as string
}
async function newGroup(request: APIRequestContext) {
  const name = 'Releases ' + crypto.randomUUID()
  const reply = await request.post('/rest/api/3/group', { data: { name } })
  expect(reply.status()).toBe(201)
  return { name, id: (await reply.json()).groupId as string }
}
const done = (page: Page) => page.locator('main ol > li').filter({ has: page.getByRole('heading', { name: 'Done', exact: true }) })
const stored = async (request: APIRequestContext, id: string) =>
  (await (await request.post('/rest/api/3/workflows', { data: { workflowIds: [id] } })).json()).workflows[0].transitions.find((m: { id: string }) => m.id === '43').conditions

test('combine rules with the keyboard, with errors at the field', async ({ page }) => {
  const group = await newGroup(page.request)
  const id = await workflow(page.request, { operation: 'ANY', conditions: [rule({ accountIds: 'allow-reporter' })] })
  await open(page, '/workflows/' + id)
  const dialog = page.getByRole('dialog')
  const add = dialog.getByRole('button', { name: 'Add rule' })
  const kind = dialog.getByLabel('New rule')
  await done(page).getByRole('button', { name: 'Edit move' }).press('Enter')

  // One rule needs no choice between any and all.
  await expect(dialog.getByLabel('People must match')).toBeHidden()
  await add.press('Enter')
  await expect(kind).toBeFocused()
  await expect(kind).toHaveAccessibleDescription(/Choose who it is about/)
  await kind.selectOption({ label: 'The reporter' })
  await add.press('Enter')
  await expect(kind).toHaveAccessibleDescription(/already in the list/)
  await kind.selectOption({ label: 'Group' })
  const target = dialog.getByLabel('Group', { exact: true })
  await add.press('Enter')
  await expect(target).toBeFocused()
  await expect(target).toHaveAccessibleDescription(/Choose a group/)

  // A chosen rule that hasn't been added doesn't get lost.
  await target.selectOption({ label: group.name })
  await dialog.getByRole('button', { name: 'Apply' }).press('Enter')
  await expect(kind).toBeFocused()
  await expect(kind).toHaveAccessibleDescription(/Add this rule first/)
  await add.press('Enter')
  await expect(dialog.getByRole('group', { name: 'Who can make this move' }).getByRole('status')).toContainText(group.name)
  await dialog.getByLabel('People must match').selectOption({ label: 'All of these rules' })

  await kind.selectOption({ label: 'People with a permission' })
  await dialog.getByLabel('People with a permission', { exact: true }).selectOption('EDIT_ISSUES')
  await add.press('Enter')
  await kind.selectOption({ label: 'Person' })
  const person = dialog.getByLabel('Person', { exact: true })
  await expect(person.getByRole('option', { name: /Ada Bello/ }).first()).toBeAttached()
  const { accountId } = await (await page.request.get('/rest/api/3/myself')).json()
  await dialog.getByLabel('Find by name or email').fill(process.env.E2E_EMAIL!)
  await person.selectOption(accountId)
  await add.press('Enter')
  await dialog.getByRole('button', { name: 'Apply' }).press('Enter')
  await expect(dialog).toBeHidden()
  await expect(done(page).getByRole('listitem')).toContainText(/Only for\s*·\s*All of these: .*The reporter.*Releases.*Permission.*Ada Bello/)
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  const saved = await stored(page.request, id)
  expect(saved.operation).toBe('ALL')
  expect(saved.conditions.map((c: { parameters: object }) => c.parameters)).toEqual([
    { accountIds: 'allow-reporter' }, { groupIds: group.id }, { permissionKeys: 'EDIT_ISSUES' }, { accountIds: accountId },
  ])
  await page.reload()
  await expect(done(page).getByRole('listitem')).toContainText('Ada Bello')
})

test('nested groups from the API stay until someone removes them', async ({ page }) => {
  const inner = { operation: 'ALL', conditions: [rule({ roleIds: '1' }), rule({ accountIds: 'allow-assignee' })] }
  const id = await workflow(page.request, { operation: 'ANY', conditions: [rule({ roleIds: '3' })], conditionGroups: [inner] })
  const before = await stored(page.request, id)
  await open(page, '/workflows/' + id)
  const dialog = page.getByRole('dialog')
  const save = async () => {
    await dialog.getByRole('button', { name: 'Apply' }).click()
    await expect(dialog).toBeHidden()
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  }
  await done(page).getByRole('button', { name: 'Edit move' }).click()
  await expect(dialog.getByRole('listitem').filter({ hasText: 'comes from the API' })).toContainText(/All of these: .*Administrator.*The assignee/)
  await dialog.getByLabel('Name').fill('Release')
  await save()
  expect(await stored(page.request, id)).toEqual(before)

  await page.reload()
  await done(page).getByRole('button', { name: 'Edit move' }).click()
  await dialog.getByRole('button', { name: /^Remove rule: All of these/ }).click()
  await save()
  expect((await stored(page.request, id)).conditionGroups).toEqual([])
})

test('a group that a workflow names can’t be deleted', async ({ page }) => {
  const group = await newGroup(page.request)
  await workflow(page.request, { operation: 'ANY', conditions: [rule({ groupIds: group.id })] })
  await open(page, '/people/groups')
  await page.getByRole('listitem').filter({ hasText: group.name }).getByRole('button', { name: 'Delete' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'First remove it there' })).toContainText(/[0-9a-f]{8}-/)
})

test('the issue says what a missing move needs', async ({ page }) => {
  const group = await newGroup(page.request)
  const issue = await newIssue(page.request)
  const { accountId } = await (await page.request.get('/rest/api/3/myself')).json()
  const workflowId = await workflow(page.request, { operation: 'ALL', conditions: [
    rule({ groupIds: group.id }), rule({ accountIds: 'allow-assignee' }), rule({ accountIds: 'allow-reporter' }),
  ] })
  expect((await page.request.put(`/rest/gidora/1/project/${issue.split('-')[0]}/workflow`, { data: { workflowId } })).status()).toBe(204)
  await open(page, '/browse/' + issue)
  const edit = page.getByRole('button', { name: /Edit: Status/ })
  await edit.click()
  await expect(page.getByLabel('Status', { exact: true }).getByRole('option')).toHaveText(['To Do', 'Begin'])
  const ship = page.getByRole('listitem').filter({ hasText: 'Ship' })
  await expect(ship).toContainText(group.name)
  await expect(ship).toContainText('The assignee')
  await expect(ship).not.toContainText('The reporter')

  expect((await page.request.put(`/rest/api/3/issue/${issue}/assignee`, { data: { accountId } })).status()).toBe(204)
  expect((await page.request.post('/rest/api/3/group/user?groupId=' + group.id, { data: { accountId } })).status()).toBe(201)
  await page.reload()
  await edit.click()
  await expect(page.getByLabel('Status', { exact: true }).getByRole('option', { name: 'Ship' })).toBeAttached()
  await expect(page.getByText('Moves you can’t make')).toBeHidden()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`rules and reasons fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const text = messages[locale]
    const group = await newGroup(page.request)
    const issue = await newIssue(page.request)
    const workflowId = await workflow(page.request, { operation: 'ALL', conditions: [
      rule({ groupIds: group.id, roleIds: '3', accountIds: 'allow-assignee' }), rule({ permissionKeys: 'EDIT_ISSUES' }),
    ], conditionGroups: [{ operation: 'ANY', conditions: [rule({ accountIds: 'allow-reporter' }), rule({ roleIds: '2' })] }] })
    await page.request.put(`/rest/gidora/1/project/${issue.split('-')[0]}/workflow`, { data: { workflowId } })
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, '/workflows/' + workflowId, locale, theme)
    await check()
    await page.locator('main ol > li').last().locator('ul button').first().click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(text['rules.kind']).selectOption('accountIds')
    await dialog.getByRole('button', { name: text['rules.add'] }).click()
    await expect(dialog.getByLabel(text['members.person'], { exact: true })).toBeFocused()
    expect(await dialog.evaluate((el) => [el, ...el.querySelectorAll('div')].every((x) => x.scrollWidth <= x.clientWidth))).toBe(true)
    await check()

    await page.goto('/browse/' + issue)
    await page.getByRole('button', { name: new RegExp(text['issue.status']) }).first().click()
    await expect(page.getByText(text['issue.unavailable'])).toBeVisible()
    await check()
  })
}
