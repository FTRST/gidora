import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const main = (page: Page) => page.locator('main')
const button = (page: Page, name: string) => main(page).getByRole('button', { name, exact: true })
const link = (page: Page, name: string) => main(page).getByRole('link', { name, exact: true })
const chart = (page: Page) => main(page).getByRole('img', { name: 'Burndown' })
const part = (page: Page, name: string) => main(page).locator('section').filter({ has: page.getByRole('heading', { level: 2, name, exact: true }) })

const work = (issues: number, estimate: string, missing = 0) => ({ issues, estimate, missing })
const day = (n: number) => `2027-01-${String(n).padStart(2, '0')}`
/** A closed sprint of a whole week, which the mock server can't have lived through. */
function report(key: string, name = 'Week 1') {
  const issue = (n: number, outcome: string, added: boolean, estimate?: string) => ({ id: String(n), key: `${key}-${n}`, summary: `Issue ${n}`, outcome, added, estimate })
  const steps = [[8, 0], [6, 2], [7.5, 2], [5.5, 3]]
  return {
    sprint: { id: 7, self: '', state: 'closed', name, goal: 'Faster search', originBoardId: 1, startDate: `${day(4)}T12:00:00.000Z`, endDate: `${day(9)}T12:00:00.000Z`, completeDate: `${day(7)}T12:00:00.000Z` },
    projectKey: key, start: `${day(4)}T12:00:00.000Z`, recorded: true, plannedDay: day(9), guessed: false, field: { id: 'customfield_1', name: 'Points' },
    atStart: { open: work(3, '8'), finished: work(0, '0') },
    days: [4, 5, 6, 7, 8, 9].map((d, n) => ({ day: day(d), ...(steps[n] && { progress: { open: work(3, String(steps[n]![0]), 1), finished: work(n, String(steps[n]![1])) } }) })),
    totals: { finished: work(3, '3'), unfinished: work(2, '5.5', 1), added: work(2, '1.5', 1), removed: work(1, '2') },
    issues: [issue(1, 'finished', false, '1'), issue(2, 'finished', false, '1'), issue(3, 'finished', true, '1'), issue(4, 'unfinished', false, '5.5'), issue(5, 'unfinished', false), issue(6, 'removed', true, '0.5')],
  }
}
async function answer(page: Page, body: object) {
  await page.route('**/sprint/7/report?*', (route) => route.fulfill({ json: body }))
}
const projectOf = async (page: Page) => (await newIssue(page.request)).split('-')[0]!
/** A project with one issue in an active sprint. */
async function active(page: Page) {
  const key = await projectOf(page)
  const board = (await (await page.request.get(`/rest/agile/1.0/board?projectKeyOrId=${key}`)).json()).values[0].id
  const id = (await (await page.request.post('/rest/agile/1.0/sprint', { data: { name: 'Week 1', originBoardId: board } })).json()).id as number
  expect((await page.request.post(`/rest/agile/1.0/sprint/${id}/issue`, { data: { issues: [`${key}-1`] } })).status()).toBe(204)
  const data = { state: 'active', startDate: new Date().toISOString(), endDate: new Date(Date.now() + 5 * 864e5).toISOString() }
  expect((await page.request.post(`/rest/agile/1.0/sprint/${id}`, { data })).status()).toBe(200)
  return { key, id }
}

test('the board leads to the report of its sprint, also after completing it', async ({ page }) => {
  const { key, id } = await active(page)
  await open(page, `/board?project=${key}`)
  await link(page, 'Sprint report · Week 1').click()
  await expect(page).toHaveURL(`/projects/${key}/sprints/${id}`)
  await expect(page).toHaveTitle(new RegExp(`Week 1 · ${key}`))
  await expect(chart(page)).toBeVisible()
  await expect(main(page)).toContainText('Open work: 1. Finished work: 0.')
  await expect(main(page)).toContainText('This report counts the issues that you can see today.')
  // The numbers of the active one only: no lists yet.
  await expect(main(page).getByRole('heading', { level: 2 })).toHaveText(['Week 1', 'Burndown'])

  await link(page, 'Board').click()
  await button(page, 'Complete sprint · Week 1').click()
  await page.getByRole('dialog').getByRole('button', { name: 'Complete sprint' }).click()
  await expect(main(page)).toContainText('Completed the sprint Week 1.')
  await link(page, 'Sprint report').click()
  await expect(page).toHaveURL(`/projects/${key}/sprints/${id}`)
  await expect(part(page, 'Not finished').getByRole('link')).toHaveText(new RegExp(`${key}-1`))
  await link(page, 'Closed sprints').click()
  await link(page, 'Sprint report · Week 1').click()
  await expect(page).toHaveURL(`/projects/${key}/sprints/${id}`)
})

test('shows what became of the issues, with links', async ({ page }) => {
  const key = await projectOf(page)
  await answer(page, report(key))
  await open(page, `/projects/${key}/sprints/7`)
  const items = (name: string) => part(page, name).getByRole('listitem')
  await expect(part(page, 'Finished').locator('ol > li')).toHaveText([/-1/, /-2/, /-3.*Added later/])
  await expect(part(page, 'Not finished')).toContainText('Estimate 5.5 · 1 without an estimate')
  await expect(items('Not finished')).toHaveCount(2)
  await expect(items('Added after the start')).toHaveText([/-3.*Was finished/, /-6.*Removed later/])
  await expect(items('Removed after the start')).toHaveText([/-6.*Added later/])
  await link(page, `${key}-1 Issue 1 Estimate 1`).click()
  await expect(page).toHaveURL(`/browse/${key}-1`)
})

test('counts estimates or issues, and shows the table by keyboard', async ({ page }) => {
  const key = await projectOf(page)
  await answer(page, report(key))
  await open(page, `/projects/${key}/sprints/7`)
  await expect(main(page)).toContainText('Open work: Estimate 5.5 (1 without an estimate). Finished work: Estimate 3.')
  await button(page, 'Show as table · Burndown').press('Enter')
  await expect(button(page, 'Hide table · Burndown')).toBeFocused()
  const table = page.getByRole('table', { name: 'Burndown' })
  await expect(table.getByRole('row')).toHaveCount(8)
  await expect(table.getByRole('row').nth(1)).toHaveText(/Start\s*8\s*0\s*8/)
  await expect(table.getByRole('row').nth(3)).toHaveText(/Jan 5, 2027\s*6\s*2\s*5\.33/)
  // Days that didn't come have only the guideline.
  await expect(table.getByRole('row').last()).toHaveText(/Jan 9, 2027\s*–\s*–\s*0/)
  await main(page).getByLabel('Count by').selectOption({ label: 'Issues' })
  await expect(page).toHaveURL(/by=issues/)
  await expect(table.getByRole('row').nth(1)).toHaveText(/Start\s*3\s*0\s*3/)
  await page.reload()
  await expect(main(page)).toContainText('Open work: 3. Finished work: 3.')
})

test('pointing at a day shows its numbers', async ({ page }) => {
  const key = await projectOf(page)
  await answer(page, report(key))
  await open(page, `/projects/${key}/sprints/7`)
  await chart(page).scrollIntoViewIfNeeded()
  const box = (await chart(page).boundingBox())!
  await page.mouse.move(box.x + box.width - 4, box.y + 40)
  await expect(main(page).getByText('Jan 9, 2027', { exact: true })).toHaveCount(1)
  await page.mouse.move(box.x + box.width / 2, box.y - 60)
  await expect(main(page).getByText('Jan 9, 2027', { exact: true })).toHaveCount(0)
})

test('says what is uncertain, and why there is no burndown', async ({ page }) => {
  const key = await projectOf(page)
  const body = report(key)
  await answer(page, { ...body, guessed: true, recorded: false })
  await open(page, `/projects/${key}/sprints/7`)
  await expect(main(page)).toContainText('Some of these issues were imported.')
  await expect(main(page)).toContainText('The report uses its start date.')

  await answer(page, { ...body, start: `${day(6)}T12:00:00.000Z` })
  await page.reload()
  await expect(main(page)).toContainText('This sprint was started on Jan 6, 2027.')

  const { added: _added, removed: _removed, ...totals } = body.totals
  await answer(page, { ...body, start: undefined, atStart: undefined, days: [], totals, noBurndown: 'unknown' })
  await page.reload()
  await expect(main(page)).toContainText('No burndown for this sprint')
  await expect(chart(page)).toHaveCount(0)
  await expect(part(page, 'Finished')).toBeVisible()
  await expect(part(page, 'Added after the start')).toHaveCount(0)
})

test('shows more issues of a long list', async ({ page }) => {
  const key = await projectOf(page)
  const body = report(key)
  const issues = Array.from({ length: 60 }, (_, n) => ({ ...body.issues[0]!, id: String(n), key: `${key}-${n + 1}` }))
  await answer(page, { ...body, issues, totals: { ...body.totals, finished: work(60, '60') } })
  await open(page, `/projects/${key}/sprints/7`)
  const items = part(page, 'Finished').getByRole('listitem')
  await expect(items).toHaveCount(50)
  await button(page, 'Show more · Finished').press('Enter')
  await expect(items).toHaveCount(60)
  await expect(items.nth(50)).toBeFocused()
})

test('says when the sprint is missing or the report failed', async ({ page }) => {
  const key = await projectOf(page)
  await open(page, `/projects/${key}/sprints/999999`)
  await expect(main(page)).toContainText('Sprint not found')
  await page.route('**/sprint/7/report?*', (route) => route.fulfill({ status: 503, json: {} }))
  await page.goto(`/projects/${key}/sprints/7`)
  await expect(main(page)).toContainText('Something went wrong')
  await answer(page, report(key))
  await button(page, 'Try again').click()
  await expect(chart(page)).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the report in ${locale}, ${theme} fits the window and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = await projectOf(page)
    await answer(page, report(key, 'x'.repeat(255)))
    await open(page, `/projects/${key}/sprints/7`, locale, theme)
    await expect(main(page).locator('figure svg[role=img]')).toBeVisible()
    await main(page).locator('figure button').click()
    await expect(main(page).getByRole('table')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
