import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { newIssue, open } from './helpers'

/** Adds a workflow in which only these people can start or finish an issue. */
async function restricted(request: APIRequestContext, parameters: object) {
  const name = crypto.randomUUID()
  const conditions = { operation: 'ANY', conditions: [{ ruleKey: 'system:restrict-issue-transition', parameters }] }
  const reply = await request.post('/rest/api/3/workflows/create', { data: { workflows: [{
    name, statuses: ['1', '2', '3'].map((statusReference) => ({ statusReference })),
    transitions: [
      { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: '1' },
      { id: '42', name: 'Begin', type: 'GLOBAL', toStatusReference: '2', conditions },
      { id: '43', name: 'Ship', type: 'GLOBAL', toStatusReference: '3', conditions },
    ],
  }] } })
  expect(reply.status(), await reply.text()).toBe(200)
  const { workflows } = await reply.json()
  return { name, id: workflows[0].id as string }
}
const row = (page: Page, status: string) => page.locator('main ol > li').filter({ has: page.getByRole('heading', { name: status, exact: true }) })

test('choose who can make a move with the keyboard, save it and copy it', async ({ page }) => {
  const { name, id } = await restricted(page.request, { accountIds: 'allow-reporter' })
  await open(page, '/workflows/' + id)
  const done = row(page, 'Done')
  const dialog = page.getByRole('dialog')
  await expect(done.getByRole('listitem')).toContainText(/Only for\s*·\s*The reporter/)
  await done.getByRole('button', { name: 'Edit move' }).press('Enter')
  await expect(dialog.getByRole('group', { name: 'Who can make this move' })).toHaveAccessibleDescription(/Without rules, everyone/)
  const remove = (rule: string) => dialog.getByRole('button', { name: `Remove rule: ${rule}` })
  await remove('The reporter').press('Enter')
  await expect(remove('The reporter')).toBeHidden()

  // Closing asks first, and then nothing has changed.
  await page.keyboard.press('Escape')
  await dialog.getByRole('button', { name: /Discard/ }).click()
  await expect(dialog).toBeHidden()
  await expect(done.getByRole('listitem')).toContainText('The reporter')
  await done.getByRole('button', { name: 'Edit move' }).press('Enter')
  await remove('The reporter').press('Enter')
  await dialog.getByLabel('New rule').selectOption({ label: 'Project role' })
  await dialog.getByLabel('Project role', { exact: true }).selectOption({ label: 'Viewer' })
  await dialog.getByRole('button', { name: 'Add rule' }).press('Enter')
  await dialog.getByLabel('New rule').selectOption({ label: 'The assignee' })
  await dialog.getByRole('button', { name: 'Add rule' }).press('Enter')
  await dialog.getByRole('button', { name: 'Apply' }).press('Enter')
  await expect(done.getByRole('listitem')).toContainText(/Only for\s*·\s*Any of these: \W*Role \W*Viewer\W*·\s*The assignee/)
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  await page.reload()
  await expect(done.getByRole('listitem')).toContainText(/Only for\s*·\s*Any of these: \W*Role \W*Viewer\W*·\s*The assignee/)
  await expect(row(page, 'In Progress').getByRole('listitem')).toContainText(/Only for\s*·\s*The reporter/)

  await page.getByRole('link', { name: 'Workflows' }).click()
  await page.getByRole('button', { name: 'Add workflow' }).click()
  const copy = crypto.randomUUID()
  await dialog.getByLabel('Workflow name').fill(copy)
  await dialog.getByLabel('Copy from').selectOption({ label: name })
  await dialog.getByRole('button', { name: 'Create' }).click()
  await expect(page.getByRole('heading', { name: copy })).toBeVisible()
  await expect(done.getByRole('listitem')).toContainText(/Only for\s*·\s*Any of these: \W*Role \W*Viewer\W*·\s*The assignee/)

  // Nobody chosen means everyone again.
  await done.getByRole('button', { name: 'Edit move' }).click()
  await dialog.getByRole('button', { name: /^Remove rule: .*Viewer/ }).click()
  await remove('The assignee').click()
  await dialog.getByRole('button', { name: 'Apply' }).click()
  await expect(done.getByRole('listitem')).not.toContainText('Only for')
})

test('the board and the issue say when no move is allowed', async ({ page }) => {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  const { id } = await restricted(page.request, { accountIds: 'allow-assignee' })
  expect((await page.request.put(`/rest/gidora/1/project/${key}/workflow`, { data: { workflowId: id } })).status()).toBe(204)
  const move = async () => {
    await page.getByRole('button', { name: `Move ${issue}`, exact: true }).press('Enter')
    await page.getByRole('dialog').getByLabel('Status').selectOption({ label: 'Done' })
    await page.getByRole('dialog').getByRole('button', { name: 'Move', exact: true }).press('Enter')
  }
  await open(page, `/board?project=${key}`)
  await page.getByRole('button', { name: `Move ${issue}`, exact: true }).press('Enter')
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Status').getByRole('option')).toHaveText(['To Do', 'Backlog'])
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByRole('heading', { name: /To Do 1/ })).toBeVisible()

  await page.goto('/browse/' + issue)
  await page.getByRole('button', { name: /Edit: Status/ }).click()
  await expect(page.getByLabel('Status')).toHaveAccessibleDescription(/does not allow you to change this status/)
  await expect(page.getByLabel('Status').getByRole('option')).toHaveText(['To Do'])

  const { accountId } = await (await page.request.get('/rest/api/3/myself')).json()
  expect((await page.request.put(`/rest/api/3/issue/${issue}/assignee`, { data: { accountId } })).status()).toBe(204)
  await page.goto(`/board?project=${key}`)
  await move()
  await expect(page.locator('main').getByRole('status')).toContainText(`Moved ${issue} to Done`)
})

test('deleting a role that a workflow names says where to remove it', async ({ page }) => {
  const role = 'Release ' + crypto.randomUUID()
  const made = await page.request.post('/rest/api/3/role', { data: { name: role } })
  const { name } = await restricted(page.request, { roleIds: String((await made.json()).id) })
  await open(page, '/people/roles')
  await page.getByRole('listitem').filter({ hasText: role }).getByRole('button', { name: 'Delete' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'First remove it there' })).toContainText(name)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`who can make a move fits and is accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { id } = await restricted(page.request, { roleIds: '2,3', accountIds: 'allow-assignee,allow-reporter' })
    await open(page, '/workflows/' + id, locale, theme)
    const dialog = page.getByRole('dialog')
    for (const editing of [false, true]) {
      if (editing) {
        await page.locator('main ol > li').last().locator('ul button').first().click()
        await expect(dialog.getByRole('group', { name: { en, de, he }[locale]['workflow.who'] }).getByRole('listitem')).toHaveCount(4)
        expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}
