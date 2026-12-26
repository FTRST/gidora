import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const main = (page: Page) => page.locator('main')
const button = (page: Page, name: string) => main(page).getByRole('button', { name, exact: true })
const dialog = (page: Page) => page.getByRole('dialog')
const card = (page: Page, key: string) => main(page).getByRole('link', { name: new RegExp(`${key}\\b`) })
/** The list of a sprint, or of the backlog, whose heading also has a count. */
const list = (page: Page, name: string) => main(page).locator('section').filter({ has: page.getByRole('heading', { level: 2, name: new RegExp(`^${name}( \\d+)?$`) }) })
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
async function sprint(page: Page, board: number, name: string, issues: string[] = [], active = false) {
  const made = await page.request.post('/rest/agile/1.0/sprint', { data: { name, originBoardId: board, goal: 'Faster search' } })
  expect(made.status()).toBe(201)
  const { id } = await made.json()
  if (issues.length) expect((await page.request.post(`/rest/agile/1.0/sprint/${id}/issue`, { data: { issues } })).status()).toBe(204)
  if (active) {
    const data = { state: 'active', startDate: new Date().toISOString(), endDate: new Date(Date.now() + 14 * 86400000).toISOString() }
    expect((await page.request.post(`/rest/agile/1.0/sprint/${id}`, { data })).status()).toBe(200)
  }
  return id as number
}
async function finish(page: Page, issue: string) {
  const reply = await page.request.post(`/rest/api/3/issue/${issue}/transitions`, { data: { transition: { id: '3' } } })
  expect(reply.status()).toBe(204)
}

test('plans, starts and completes a sprint with the keyboard', async ({ page }) => {
  const { key } = await project(page)
  await open(page, `/backlog?project=${key}`)
  await button(page, 'Create sprint').press('Enter')
  await expect(dialog(page)).toContainText('the board shows only the issues of the active one')
  await dialog(page).getByRole('button', { name: 'Create', exact: true }).press('Enter')
  await expect(dialog(page).getByLabel('Name')).toBeFocused()
  await expect(dialog(page)).toContainText('Enter a name')
  await dialog(page).getByLabel('Name').fill('Week 1')
  await dialog(page).getByLabel('Goal').fill('Faster search')
  await dialog(page).getByRole('button', { name: 'Create', exact: true }).press('Enter')
  await said(page, 'Created the sprint Week 1.')
  await expect(list(page, 'Week 1')).toContainText('No issues in this sprint')
  await expect(list(page, 'Backlog').getByRole('listitem')).toHaveCount(2)

  await button(page, `Move ${key}-1`).press('Enter')
  await dialog(page).getByLabel('Sprint or backlog').selectOption({ label: 'Week 1' })
  await dialog(page).getByRole('button', { name: 'Move', exact: true }).press('Enter')
  await said(page, `Moved ${key}-1 to Week 1, position 1.`)
  await expect(card(page, `${key}-1`)).toBeFocused()
  await expect(list(page, 'Week 1').getByRole('listitem')).toHaveCount(1)

  await page.goto(`/board?project=${key}`)
  await expect(page.getByText('No sprint is active')).toBeVisible()
  await main(page).getByRole('link', { name: 'Backlog' }).click()
  await button(page, 'Start sprint · Week 1').press('Enter')
  await expect(dialog(page).getByLabel('End date')).not.toHaveValue('')
  await dialog(page).getByRole('button', { name: 'Start sprint' }).press('Enter')
  await said(page, 'Started the sprint Week 1.')
  await expect(page.getByRole('heading', { name: 'Week 1', exact: true })).toBeFocused()

  await page.goto(`/board?project=${key}`)
  await expect(main(page)).toContainText('Faster search')
  await expect(card(page, `${key}-1`)).toBeVisible()
  await expect(card(page, `${key}-2`)).toHaveCount(0)
  await button(page, 'Complete sprint · Week 1').press('Enter')
  await expect(dialog(page)).toContainText('Finished issues: 0. Unfinished issues: 1.')
  await dialog(page).getByRole('button', { name: 'Complete sprint' }).press('Enter')
  await expect(page.getByText('No sprint is active')).toBeVisible()
  await page.goto(`/backlog?project=${key}`)
  await expect(list(page, 'Backlog').getByRole('listitem')).toHaveCount(2)
})

test('dragging moves an issue between the lists and keeps its position', async ({ page }) => {
  const { key, board } = await project(page, 3)
  await sprint(page, board, 'Week 1', [`${key}-1`])
  await open(page, `/backlog?project=${key}`)
  await card(page, `${key}-3`).dragTo(card(page, `${key}-1`), { targetPosition: { x: 12, y: 12 } })
  await said(page, `Moved ${key}-3 to Week 1, position 1.`)
  await page.reload()
  await expect(list(page, 'Week 1').getByRole('listitem').first()).toContainText(`${key}-3`)
  await expect(list(page, 'Backlog').getByRole('listitem')).toHaveCount(1)
})

test('unfinished issues can go to the next sprint, and finished ones stay', async ({ page }) => {
  const { key, board } = await project(page)
  await sprint(page, board, 'Week 1', [`${key}-1`, `${key}-2`], true)
  await sprint(page, board, 'Week 2')
  await open(page, `/backlog?project=${key}`)
  await button(page, 'Complete sprint · Week 1').click()
  await expect(dialog(page)).toContainText('Unfinished issues: 2.')
  // Someone finishes an issue while the dialog is open.
  await finish(page, `${key}-1`)
  await dialog(page).getByLabel('Move unfinished issues to').selectOption({ label: 'Week 2' })
  await dialog(page).getByRole('button', { name: 'Complete sprint' }).click()
  await expect(dialog(page).getByRole('alert').last()).toContainText('have changed')
  await expect(dialog(page)).toContainText('Finished issues: 1. Unfinished issues: 1.')
  await dialog(page).getByRole('button', { name: 'Complete sprint' }).click()
  await said(page, 'Completed the sprint Week 1.')
  await expect(list(page, 'Week 2').getByRole('listitem')).toHaveCount(1)
  await expect(card(page, `${key}-1`)).toHaveCount(0)

  await page.goto(`/browse/${key}-1?activity=history`)
  await expect(main(page)).toContainText('Week 1 · Closed')
  await expect(main(page).getByRole('link', { name: 'On the board' })).toHaveCount(0)
  await page.goto(`/browse/${key}-2`)
  await main(page).getByRole('link', { name: 'In a planned sprint' }).click()
  await expect(page).toHaveURL(`/backlog?project=${key}`)
})

test('edits and deletes a sprint, whose issues go to the backlog', async ({ page }) => {
  const { key, board } = await project(page)
  await sprint(page, board, 'Week 1', [`${key}-1`])
  await open(page, `/backlog?project=${key}`)
  await button(page, 'Edit sprint · Week 1').click()
  await dialog(page).getByLabel('Name').fill('First week')
  await dialog(page).getByLabel('Start date').fill('2027-01-18')
  await dialog(page).getByLabel('End date').fill('2027-01-04')
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await expect(dialog(page)).toContainText('must end after it starts')
  await dialog(page).getByLabel('End date').fill('2027-01-29')
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await said(page, 'Saved the sprint First week.')
  await expect(list(page, 'First week')).toContainText('Until Jan 29, 2027')
  await button(page, 'Delete sprint · First week').click()
  await dialog(page).getByRole('button', { name: 'Delete' }).click()
  await said(page, 'Deleted the sprint First week.')
  await expect(card(page, `${key}-1`)).toBeVisible()
  // Without sprints the others are on the board again.
  await page.goto(`/board?project=${key}`)
  await expect(card(page, `${key}-2`)).toBeVisible()
  await expect(card(page, `${key}-1`)).toHaveCount(0)
})

test('says why a sprint can’t start or be saved', async ({ page }) => {
  const { key, board } = await project(page)
  await sprint(page, board, 'Week 1', [], true)
  const next = await sprint(page, board, 'Week 2')
  await open(page, `/backlog?project=${key}`)
  await button(page, 'Start sprint · Week 2').click()
  await expect(dialog(page)).toContainText('Another sprint is active')
  await dialog(page).locator('footer').getByRole('button', { name: 'Close' }).click()
  await button(page, 'Edit sprint · Week 2').click()
  await dialog(page).getByLabel('Name').fill('Week 3')
  await page.route(`**/rest/agile/1.0/sprint/${next}`, (route) => route.abort())
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await expect(dialog(page).getByRole('alert').last()).toContainText('Check your connection')
  await expect(dialog(page).getByLabel('Name')).toHaveValue('Week 3')
})

test('people who may not manage sprints see them without the buttons', async ({ page }) => {
  const { key, board } = await project(page)
  await sprint(page, board, 'Week 1', [`${key}-1`], true)
  await page.route('**/rest/api/3/mypermissions?*', async (route) => {
    const response = await route.fetch()
    const json = await response.json()
    json.permissions.MANAGE_SPRINTS_PERMISSION.havePermission = false
    await route.fulfill({ response, json })
  })
  await open(page, `/backlog?project=${key}`)
  await expect(list(page, 'Week 1')).toContainText('Faster search')
  await expect(button(page, `Move ${key}-1`)).toBeVisible()
  await expect(main(page).getByRole('button', { name: /sprint/ })).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`sprints in ${locale}, ${theme} fit the window and pass accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { key, board } = await project(page)
    await sprint(page, board, 'x'.repeat(255), [`${key}-1`], true)
    await sprint(page, board, 'Week 2')
    async function check() {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, `/board?project=${key}`, locale, theme)
    await expect(card(page, `${key}-1`)).toBeVisible()
    await check()
    await page.goto(`/backlog?project=${key}`)
    await expect(card(page, `${key}-1`)).toBeVisible()
    await check()
    // The dialogs to complete and to edit it. The names of their buttons include the sprint's.
    for (const n of [0, 1]) {
      await main(page).locator('section').first().getByRole('button', { name: /x{20}/ }).nth(n).click()
      await expect(dialog(page).locator('select, textarea').first()).toBeVisible()
      await check()
      await dialog(page).locator('header button').click()
      await expect(dialog(page)).toHaveCount(0)
    }
  })
}
