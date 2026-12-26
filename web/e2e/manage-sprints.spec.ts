import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const main = (page: Page) => page.locator('main')
const button = (page: Page, name: string) => main(page).getByRole('button', { name, exact: true })
const dialog = (page: Page) => page.getByRole('dialog')
const card = (page: Page, key: string) => main(page).getByRole('link', { name: new RegExp(`${key}\\b`) })
const headings = (page: Page) => main(page).getByRole('heading', { level: 2 })
/** The part of a page about one sprint. */
const part = (page: Page, name: string) => main(page).locator('section').filter({ has: page.getByRole('heading', { level: 2, name, exact: true }) })
const said = (page: Page, text: string) => expect(main(page).getByRole('status').filter({ hasText: text })).toHaveCount(1)

async function project(page: Page, count = 2) {
  const key = (await newIssue(page.request)).split('-')[0]!
  for (let n = 1; n < count; n++) {
    const fields = { project: { key }, issuetype: { name: 'Task' }, summary: 'Another issue' }
    expect((await page.request.post('/rest/api/3/issue', { data: { fields } })).status()).toBe(201)
  }
  const boards = await page.request.get(`/rest/agile/1.0/board?projectKeyOrId=${key}`)
  return { key, board: (await boards.json()).values[0].id as number }
}
async function sprint(page: Page, board: number, name: string) {
  const made = await page.request.post('/rest/agile/1.0/sprint', { data: { name, originBoardId: board, goal: 'Faster search' } })
  expect(made.status()).toBe(201)
  return (await made.json()).id as number
}
/** Adds a closed sprint that had these issues. */
async function closed(page: Page, board: number, name: string, issues: string[] = []) {
  const id = await sprint(page, board, name)
  const one = `/rest/agile/1.0/sprint/${id}`
  if (issues.length) expect((await page.request.post(`${one}/issue`, { data: { issues } })).status()).toBe(204)
  const dates = { startDate: '2027-01-04T09:00:00.000Z', endDate: '2027-01-18T09:00:00.000Z' }
  for (const data of [{ state: 'active', ...dates }, { state: 'closed' }]) expect((await page.request.post(one, { data })).status()).toBe(200)
  return id
}
async function finish(page: Page, issue: string) {
  expect((await page.request.post(`/rest/api/3/issue/${issue}/transitions`, { data: { transition: { id: '3' } } })).status()).toBe(204)
}
/** Answers as if the person didn't have these permissions. */
async function without(page: Page, ...keys: string[]) {
  await page.route('**/rest/api/3/mypermissions?*', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    for (const key of keys) json.permissions[key].havePermission = false
    await route.fulfill({ response, json })
  })
}

test('shows closed sprints with their issues, and renames and deletes them', async ({ page }) => {
  const { key, board } = await project(page)
  await finish(page, `${key}-1`)
  await closed(page, board, 'Week 1', [`${key}-1`, `${key}-2`])
  await closed(page, board, 'Week 2')
  await open(page, `/backlog?project=${key}`)
  await expect(card(page, `${key}-1`)).toHaveCount(0)
  await main(page).getByRole('link', { name: 'Closed sprints' }).click()
  await expect(page).toHaveURL(`/projects/${key}/sprints`)
  await expect(headings(page)).toHaveText(['Week 2', 'Week 1'])
  await expect(part(page, 'Week 2')).toContainText('No issues in this sprint')
  const week = part(page, 'Week 1')
  await expect(week).toContainText('Finished issues: 1. Unfinished issues: 1.')
  await expect(week).toContainText('Faster search')
  await button(page, 'Show issues · Week 1').press('Enter')
  await expect(week.getByRole('listitem')).toHaveCount(2)
  await expect(week.getByRole('listitem').first()).toContainText('Done')
  await expect(button(page, 'Hide issues · Week 1')).toBeFocused()

  await button(page, 'Edit sprint · Week 1').click()
  await expect(dialog(page).getByLabel('Start date')).toHaveCount(0)
  await dialog(page).getByLabel('Name').fill('First week')
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await said(page, 'Saved the sprint First week.')
  await expect(headings(page)).toHaveText(['Week 2', 'First week'])

  await button(page, 'Delete sprint · First week').click()
  await expect(dialog(page)).toContainText('The issues themselves stay')
  await dialog(page).getByRole('button', { name: 'Delete' }).click()
  await said(page, 'Deleted the sprint First week.')
  await expect(headings(page)).toHaveText(['Week 2'])
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
  await main(page).getByRole('link', { name: 'Backlog' }).click()
  await expect(card(page, `${key}-1`)).toBeVisible()
})

test('loads more closed sprints, and tries again after a failure', async ({ page }) => {
  const { key, board } = await project(page, 1)
  for (let n = 1; n <= 21; n++) await closed(page, board, `Week ${n}`)
  await page.route('**/closed-sprints?*', (route) => route.abort())
  await open(page, `/projects/${key}/sprints`)
  await expect(main(page)).toContainText('Check your connection')
  await page.unroute('**/closed-sprints?*')
  await button(page, 'Try again').click()
  await expect(headings(page)).toHaveCount(20)
  await expect(headings(page).first()).toHaveText('Week 21')
  await button(page, 'Show more').press('Enter')
  await expect(headings(page)).toHaveCount(21)
  await expect(button(page, 'Show more')).toHaveCount(0)
})

test('says when there are no closed sprints or no such project', async ({ page }) => {
  const { key } = await project(page, 1)
  await open(page, `/projects/${key}/sprints`)
  await expect(main(page)).toContainText('No sprint has been completed yet')
  await page.goto('/projects/NONE/sprints')
  await expect(main(page)).toContainText('Project not found')
})

test('only administrators of the project get the button to delete a closed sprint', async ({ page }) => {
  const { key, board } = await project(page, 1)
  await closed(page, board, 'Week 1')
  await without(page, 'ADMINISTER_PROJECTS')
  await open(page, `/projects/${key}/sprints`)
  await expect(button(page, 'Edit sprint · Week 1')).toBeVisible()
  await expect(button(page, 'Delete sprint · Week 1')).toHaveCount(0)
})

test('moves planned sprints up and down with the keyboard', async ({ page }) => {
  const { key, board } = await project(page, 1)
  for (const name of ['A', 'B', 'C']) await sprint(page, board, name)
  await open(page, `/backlog?project=${key}`)
  const order = (...names: string[]) => expect(headings(page).locator('bdi')).toHaveText([...names, 'Backlog'])
  await order('A', 'B', 'C')
  await expect(button(page, 'Move up · A')).toHaveCount(0)
  await expect(button(page, 'Move down · C')).toHaveCount(0)
  await button(page, 'Move up · C').press('Enter')
  await said(page, 'Moved the sprint C up.')
  await order('A', 'C', 'B')
  await expect(button(page, 'Move up · C')).toBeFocused()
  await page.keyboard.press('Enter')
  await order('C', 'A', 'B')
  // It's the first one now, and the button is gone.
  await expect(page.getByRole('heading', { level: 2, name: 'C', exact: true })).toBeFocused()
  await page.reload()
  await order('C', 'A', 'B')

  await page.route('**/swap', (route) => route.abort())
  await button(page, 'Move down · C').click()
  await expect(main(page).getByRole('alert').filter({ hasText: 'Check your connection' })).toBeVisible()
  await order('C', 'A', 'B')
})

test('leaves finished issues out of the backlog and shows them again', async ({ page }) => {
  const { key, board } = await project(page)
  await finish(page, `${key}-1`)
  await open(page, `/backlog?project=${key}`)
  await expect(button(page, 'Create sprint')).toBeVisible()
  await expect(button(page, 'Leave finished issues out of the backlog')).toHaveCount(0)
  await sprint(page, board, 'Week 1')
  await page.reload()
  await expect(card(page, `${key}-1`)).toBeVisible()
  await button(page, 'Leave finished issues out of the backlog').press('Enter')
  await said(page, 'The backlog no longer shows finished issues.')
  await expect(card(page, `${key}-1`)).toHaveCount(0)
  await expect(card(page, `${key}-2`)).toBeVisible()
  await expect(button(page, 'Show finished issues in the backlog')).toBeFocused()
  await button(page, 'Delete sprint · Week 1').click()
  await expect(dialog(page)).toContainText('Finished ones won’t appear there')
  await dialog(page).getByRole('button', { name: 'Cancel' }).click()

  // It's on neither page, so the issue doesn't link to one.
  await page.goto(`/browse/${key}-1`)
  await expect(main(page)).toContainText('It breaks')
  await expect(main(page).getByRole('link', { name: 'On the board' })).toHaveCount(0)
  await expect(main(page).getByRole('link', { name: 'In the backlog' })).toHaveCount(0)

  await page.goto(`/backlog?project=${key}`)
  await button(page, 'Show finished issues in the backlog').click()
  await expect(card(page, `${key}-1`)).toBeVisible()
})

test('offers to leave them out with the first sprint', async ({ page }) => {
  const { key } = await project(page)
  await finish(page, `${key}-1`)
  await open(page, `/backlog?project=${key}`)
  await button(page, 'Create sprint').click()
  await dialog(page).getByLabel('Name').fill('Week 1')
  await dialog(page).getByRole('checkbox', { name: 'Leave finished issues out of the backlog' }).check()
  await dialog(page).getByRole('button', { name: 'Create', exact: true }).click()
  await said(page, 'Created the sprint Week 1.')
  await expect(card(page, `${key}-2`)).toBeVisible()
  await expect(card(page, `${key}-1`)).toHaveCount(0)
  await button(page, 'Create sprint').click()
  await expect(dialog(page).getByLabel('Name')).toBeVisible()
  await expect(dialog(page).getByRole('checkbox')).toHaveCount(0)
})

test('people who may not manage sprints see the order and the setting only', async ({ page }) => {
  const { key, board } = await project(page)
  for (const name of ['A', 'B']) await sprint(page, board, name)
  expect((await page.request.put(`/rest/gidora/1/project/${key}/backlog-settings`, { data: { withoutFinished: true } })).status()).toBe(204)
  await without(page, 'MANAGE_SPRINTS_PERMISSION')
  await open(page, `/backlog?project=${key}`)
  await expect(main(page)).toContainText('This backlog leaves out finished issues.')
  await expect(main(page).getByRole('button', { name: /finished issues|Move (up|down)/ })).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`managing sprints in ${locale}, ${theme} fits the window and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { key, board } = await project(page)
    await closed(page, board, 'x'.repeat(255), [`${key}-1`])
    await sprint(page, board, 'y'.repeat(255))
    await sprint(page, board, 'Week 2')
    expect((await page.request.put(`/rest/gidora/1/project/${key}/backlog-settings`, { data: { withoutFinished: true } })).status()).toBe(204)
    async function check() {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, `/backlog?project=${key}`, locale, theme)
    await expect(card(page, `${key}-1`)).toBeVisible()
    await check()
    await page.goto(`/projects/${key}/sprints`)
    // Edit, delete and show, in this order.
    const buttons = main(page).getByRole('button', { name: /x{20}/ })
    await expect(buttons).toHaveCount(3)
    await buttons.nth(2).click()
    await expect(card(page, `${key}-1`)).toBeVisible()
    await check()
    await buttons.nth(1).click()
    await expect(dialog(page)).toBeVisible()
    await check()
  })
}
