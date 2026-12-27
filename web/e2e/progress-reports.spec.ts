import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const main = (page: Page) => page.locator('main')
const button = (page: Page, name: string) => main(page).getByRole('button', { name, exact: true })
const link = (page: Page, name: string) => main(page).getByRole('link', { name, exact: true })
const chart = (page: Page, name: string) => main(page).getByRole('img', { name, exact: true })
const part = (page: Page, name: string) => main(page).locator('section').filter({ has: page.getByRole('heading', { level: 2, name, exact: true }) })
const projectOf = async (page: Page) => (await newIssue(page.request)).split('-')[0]!

const work = (issues: number, estimate: string, missing = 0) => ({ issues, estimate, missing })
/** Three closed sprints, which the mock server can't have lived through. */
function velocity(name = 'Week 1') {
  const sprint = (id: number, name: string) => ({ id, self: '', state: 'closed', name, goal: '', originBoardId: 1 })
  return {
    field: { id: 'customfield_1', name: 'Points' }, guessed: false,
    sprints: [
      { sprint: sprint(7, name), planned: work(4, '8.5', 1), finished: work(3, '6') },
      { sprint: sprint(8, 'Week 2'), planned: work(5, '10'), finished: work(5, '12') },
      { sprint: sprint(9, 'Week 3'), finished: work(2, '3') },
    ],
  }
}
const days = Array.from({ length: 21 }, (_, n) => `2027-01-${String(n + 4).padStart(2, '0')}`)
const grow = (from: number, step: number) => days.map((_, n) => from + n * step)
const history = (name = 'Review') => ({
  days, guessed: false,
  categories: [{ category: 'new', counts: grow(30, -1) }, { category: 'indeterminate', counts: grow(2, 1) }, { category: 'done', counts: grow(0, 2) }, { category: 'unknown', counts: grow(1, 0) }],
  statuses: [{ id: '1', name: 'To Do', counts: grow(30, -1) }, { id: '10', name, counts: grow(2, 1) }, { id: '3', name: 'Done', counts: grow(0, 2) }, { name: 'Old name', counts: grow(1, 0) }],
})
const progress = { name: 'Bugs', guessed: false, days: days.map((day, n) => ({ day, created: 2, finished: n % 7 === 6 ? 3 : 0 })) }

async function answer(page: Page, end: string, json: object, status = 200) {
  await page.route(`**/rest/gidora/1/**/${end}*`, (route) => route.fulfill({ status, json }))
}

test('the board and the closed sprints lead to the reports of a project', async ({ page }) => {
  const key = await projectOf(page)
  await open(page, `/board?project=${key}`)
  await link(page, 'Reports').click()
  await expect(page).toHaveURL(`/projects/${key}/reports`)
  await expect(page).toHaveTitle(new RegExp(`Reports · ${key}`))
  await expect(main(page)).toContainText('This report counts the issues that you can see today.')
  await expect(part(page, 'Velocity')).toContainText('No sprint has been completed yet')
  // The one issue was created today.
  await expect(chart(page, 'Issues by status')).toBeVisible()
  await expect(part(page, 'Issues by status').getByRole('row', { name: /^To Do/ })).toHaveText(/To Do\s*0\s*1/)
  await link(page, 'Closed sprints').click()
  await link(page, 'Reports').click()
  await expect(page).toHaveURL(`/projects/${key}/reports`)
})

test('velocity compares sprints, by estimates or issues', async ({ page }) => {
  const key = await projectOf(page)
  await answer(page, 'velocity', velocity())
  await open(page, `/projects/${key}/reports`)
  const section = part(page, 'Velocity')
  await expect(section.getByRole('listitem').filter({ has: page.getByRole('link') })).toHaveText([
    /Week 1.*Planned: Estimate 8.5 \(1 without an estimate\)\. Finished: Estimate 6\./, /Week 2/, /Week 3.*Planned: not known\. Finished: Estimate 3\./,
  ])
  await button(page, 'Show as table · Velocity').press('Enter')
  const rows = page.getByRole('table', { name: 'Velocity' }).getByRole('row')
  await expect(rows.nth(1)).toHaveText(/Week 1.*8\.5\s*6/)
  // Zero would be wrong.
  await expect(rows.nth(3)).toHaveText(/Week 3.*–\s*3/)
  await section.getByLabel('Count by').selectOption({ label: 'Issues' })
  await expect(page).toHaveURL(/by=issues/)
  await expect(rows.nth(1)).toHaveText(/Week 1.*4\s*3/)
  await link(page, 'Week 1').click()
  await expect(page).toHaveURL(`/projects/${key}/sprints/7`)
})

test('shows one status, and keeps the choices in the address', async ({ page }) => {
  const key = await projectOf(page)
  await answer(page, 'status-history', history())
  await open(page, `/projects/${key}/reports`)
  const section = part(page, 'Issues by status')
  await expect(section.locator('figure').getByRole('listitem')).toHaveText(['To Do', 'In Progress', 'Done', 'Unknown category'])
  await expect(section.getByRole('row', { name: /^Review/ })).toHaveText(/Review\s*2\s*22/)
  await section.getByLabel('Show', { exact: true }).selectOption({ label: 'Old name' })
  await expect(section.locator('figure').getByRole('listitem')).toHaveText(['Old name'])
  const asked = page.waitForRequest((request) => request.url().includes('status-history'))
  // Choosing through Playwright doesn't focus the field, a person's choice does.
  await section.getByLabel('Period').focus()
  await section.getByLabel('Period').selectOption({ label: 'Last 30 days' })
  const query = new URL((await asked).url()).searchParams
  expect(Date.parse(query.get('to')!) - Date.parse(query.get('from')!)).toBe(29 * 864e5)
  await expect(section.getByLabel('Period')).toBeFocused()
  await page.reload()
  await expect(section.locator('figure').getByRole('listitem')).toHaveText(['Old name'])
  await expect(section.getByLabel('Period')).toHaveValue('30')
})

test('one report that fails doesn’t hide the other', async ({ page }) => {
  const key = await projectOf(page)
  await answer(page, 'velocity', velocity())
  await answer(page, 'status-history', {}, 503)
  await open(page, `/projects/${key}/reports`)
  await expect(chart(page, 'Velocity')).toBeVisible()
  const section = part(page, 'Issues by status')
  await expect(section).toContainText('This report takes too long')
  await expect(section.getByLabel('Period')).toBeVisible()
  await answer(page, 'status-history', history())
  await section.getByRole('button', { name: 'Try again' }).click()
  await expect(chart(page, 'Issues by status')).toBeVisible()
  await page.unrouteAll()
  await page.goto('/projects/NOPE/reports')
  await expect(part(page, 'Issues by status')).toContainText('Project not found')
})

test('a saved filter leads to its report, by week or day', async ({ page }) => {
  const key = await projectOf(page)
  const reply = await page.request.post('/rest/api/3/filter', { data: { name: `Report ${key}`, jql: `project = ${key}` } })
  const { id } = await reply.json() as { id: string }
  await open(page, `/search?filter=${id}`)
  await link(page, 'Created and finished issues').click()
  await expect(page).toHaveURL(`/filters/${id}/report`)
  await expect(main(page).getByRole('heading', { level: 2 })).toHaveText(`Report ${key}`)
  await expect(main(page)).toContainText('Created: 1. Finished: 0.')

  await answer(page, 'progress', progress)
  await page.reload()
  await expect(main(page)).toContainText('Created: 42. Finished: 9.')
  await button(page, 'Show as table · Created and finished issues').click()
  const rows = page.getByRole('table', { name: 'Created and finished issues' }).getByRole('row')
  await expect(rows).toHaveCount(4)
  await expect(rows.nth(1)).toHaveText(/Week from Jan 4, 2027\s*14\s*3/)
  await main(page).getByLabel('Count by day or week').selectOption({ label: 'Day' })
  await expect(page).toHaveURL(/per=day/)
  await expect(chart(page, 'Created and finished issues')).toBeVisible()
  await button(page, 'Show as table · Created and finished issues').click()
  await expect(rows).toHaveCount(22)
})

test('says when a filter is missing, names something hidden or takes too long', async ({ page }) => {
  await open(page, '/filters/999999/report')
  await expect(main(page)).toContainText('Filter not found')
  const key = await projectOf(page)
  const { id } = await (await page.request.post('/rest/api/3/filter', { data: { name: `Hidden ${key}`, jql: '' } })).json() as { id: string }
  await answer(page, 'progress', { errors: { filter: 'No' } }, 400)
  await page.goto(`/filters/${id}/report`)
  await expect(main(page)).toContainText('Its query names something that was deleted or that you can’t see.')
  await answer(page, 'progress', {}, 503)
  await page.reload()
  await expect(main(page)).toContainText('Choose a shorter period or a filter that finds fewer issues.')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the reports in ${locale}, ${theme} fit the window and pass accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = await projectOf(page)
    await answer(page, 'velocity', velocity('x'.repeat(255)))
    await answer(page, 'status-history', history('y'.repeat(60)))
    await answer(page, 'progress', { ...progress, name: 'z'.repeat(255) })
    for (const [path, count] of [[`/projects/${key}/reports`, 2], ['/filters/1/report', 1]] as const) {
      await open(page, path, locale, theme)
      await expect(main(page).locator('figure svg[role=img]')).toHaveCount(count)
      for (const table of await main(page).locator('figure button').all()) await table.click()
      await expect(main(page).locator('figure table')).toHaveCount(count)
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}
