import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, newIssue, open } from './helpers'

const base = '/rest/api/3/dashboard'

test('choose a board and period, then open the same report', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  const { id } = await (await page.request.post(base, { data: { name: key + ' reports' } })).json()
  const { values } = await (await page.request.get('/rest/agile/1.0/board?projectKeyOrId=' + key)).json()
  await open(page, '/dashboards/' + id)
  await page.getByRole('button', { name: 'Add gadget' }).click()
  const form = page.getByRole('dialog')
  await form.getByLabel('Gadget', { exact: true }).selectOption('gidora:status-history')
  const save = form.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  const board = form.getByLabel('Board', { exact: true })
  await expect(board).toBeFocused()
  await board.selectOption(String(values[0].id))
  await form.getByLabel('Period').selectOption('30')
  await save.click()
  await expect(page.getByRole('img', { name: 'Issues by status' })).toBeVisible()
  await page.getByRole('link', { name: 'Open full report' }).click()
  await expect(page).toHaveURL(new RegExp('/projects/' + key + '/reports[?]days=30'))
  await expect(page.getByLabel('Period')).toHaveValue('30')
})

async function dashboard(page: Page) {
  const server = createMockServer()
  const send = (method: string, path: string, body: object) => server(new Request('http://localhost' + path, { method, body: JSON.stringify(body) }))
  const { id } = await (await send('POST', base, { name: 'Reports', sharePermissions: [], editPermissions: [] })).json()
  await answerWith(page, server)
  async function add(key: string, config: object, column = 0, row = 0) {
    const reply = await send('POST', base + '/' + id + '/gadget', { moduleKey: 'gidora:' + key, position: { column, row } })
    expect(reply.status).toBe(200)
    const gadget = (await reply.json()).id
    expect((await send('PUT', base + '/' + id + '/items/' + gadget + '/properties/config', config)).status).toBe(201)
  }
  return { add, send, path: '/dashboards/' + id }
}

test('share data until refresh and leave distant reports alone', async ({ page }) => {
  const { add, path } = await dashboard(page)
  for (let i = 0; i < 10; i++) await add('status-history', { boardId: 1, days: i === 9 ? 30 : 90 }, 0, i)
  let calls = 0
  page.on('request', (r) => { if (r.url().includes('/status-history?')) calls++ })
  await open(page, path)
  const cards = page.getByRole('article')
  await expect(cards.first().getByRole('img')).toBeVisible()
  await cards.nth(1).scrollIntoViewIfNeeded()
  await expect(cards.nth(1).getByRole('img')).toBeVisible()
  expect(calls).toBe(1)
  // The page keeps its height while the new answer is on its way.
  let answer = () => {}
  const held = new Promise<void>((resolve) => { answer = resolve })
  await page.route('**/status-history?*', async (route) => { await held; await route.fallback() })
  const height = () => cards.first().evaluate((e) => Math.round(e.getBoundingClientRect().height))
  const before = await height()
  await page.getByRole('button', { name: 'Refresh', exact: true }).click()
  await expect(cards.first().getByRole('img')).toHaveCount(0)
  expect(await height()).toBe(before)
  answer()
  await expect.poll(() => calls).toBe(2)
  // The ones above grow while they load, and can push it out of view again.
  await expect(async () => {
    await cards.last().scrollIntoViewIfNeeded()
    await expect(cards.last().getByRole('img')).toBeVisible({ timeout: 500 })
  }).toPass()
  expect(calls).toBe(3)
})

test('unavailable sources and a missing active sprint have no links', async ({ page }) => {
  const { add, path } = await dashboard(page)
  await add('velocity', { boardId: 999 })
  await add('sprint-burndown', { boardId: 1 }, 1)
  await add('created-finished', { filterId: 999 }, 2)
  await open(page, path)
  await expect(page.getByRole('article')).toHaveCount(3)
  await page.getByRole('article').last().scrollIntoViewIfNeeded()
  await expect(page.getByText('Board not found')).toBeVisible()
  await expect(page.getByText('No sprint is active')).toBeVisible()
  await expect(page.getByText('You can’t see this filter')).toBeVisible()
  await expect(page.getByRole('article').getByRole('link')).toHaveCount(0)
})

test('active, last and fixed sprints resolve to full reports and share their numbers', async ({ page }) => {
  const { add, path } = await dashboard(page)
  await add('sprint-burndown', { boardId: 1, by: 'issues' })
  await add('sprint-burndown', { boardId: 1, sprint: 'last', by: 'issues' }, 1)
  await add('sprint-burndown', { boardId: 1, sprint: 7 }, 2)
  const sprint = (id: number) => ({ id, name: 'Week ' + id, state: id === 8 ? 'active' : 'closed' })
  await page.route('**/board/1/sprint?state=active', (route) => route.fulfill({ json: { values: [sprint(8)] } }))
  await page.route('**/DEMO/closed-sprints?maxResults=1', (route) => route.fulfill({ json: { values: [{ sprint: sprint(7) }] } }))
  const requests: number[] = []
  await page.route('**/sprint/*/report?*', (route) => {
    const id = Number(new URL(route.request().url()).pathname.split('/').at(-2))
    requests.push(id)
    const progress = { open: { issues: id, estimate: '12' }, finished: { issues: 0, estimate: '0' } }
    return route.fulfill({ json: {
      projectKey: 'DEMO', sprint: sprint(id), atStart: progress, field: { name: 'Points' },
      days: [{ day: '2027-01-04', progress }],
    } })
  })
  await open(page, path)
  for (const [index, id] of [8, 7, 7].entries()) {
    const card = page.getByRole('article').nth(index)
    await card.scrollIntoViewIfNeeded()
    await expect(card.getByRole('link')).toHaveAttribute('href', `/projects/DEMO/sprints/${id}?by=${index === 2 ? 'estimates' : 'issues'}`)
    await card.locator('figure button').click()
    await expect(card.getByRole('row').last()).toContainText(index === 2 ? '12' : String(id))
  }
  expect(requests.sort()).toEqual([7, 8])
})

test('a filter and velocity link to their own choices', async ({ page }) => {
  const { add, path } = await dashboard(page)
  await add('created-finished', { filterId: 50001, days: 365, per: 'day' })
  await add('velocity', { boardId: 1, by: 'issues' }, 1)
  await page.route('**/50001/progress?*', (route) => route.fulfill({ json: {
    name: 'Mine', days: [{ day: '2027-01-04', created: 3, finished: 2 }],
  } }))
  await page.route('**/DEMO/velocity', (route) => route.fulfill({ json: {
    sprints: [{ sprint: { id: 7, name: 'First week' }, planned: { issues: 4 }, finished: { issues: 3 } }],
  } }))
  await open(page, path)
  const cards = page.getByRole('article')
  await expect(cards.first()).toContainText('Created: 3. Finished: 2.')
  await expect(cards.first().getByRole('link')).toHaveAttribute('href', '/filters/50001/report?days=365&per=day')
  await cards.last().scrollIntoViewIfNeeded()
  await expect(cards.last().getByRole('img')).toBeVisible()
  await expect(cards.last().getByRole('link')).toHaveAttribute('href', '/projects/DEMO/reports?by=issues')
})

test('returning to a dashboard after an archive removes the report', async ({ page }) => {
  const { add, send, path } = await dashboard(page)
  await add('status-history', { boardId: 1 })
  await open(page, path)
  const card = page.getByRole('article')
  await expect(card.getByRole('img')).toBeVisible()
  await page.clock.setFixedTime(new Date('2027-01-04T12:00:00Z'))
  const visibility = (hidden: boolean) => page.evaluate((value) => {
    Object.defineProperty(document, 'hidden', { configurable: true, value })
    document.dispatchEvent(new Event('visibilitychange'))
  }, hidden)
  await visibility(true)
  expect((await send('POST', '/rest/api/3/project/DEMO/archive', {})).status).toBe(204)
  await page.clock.setFixedTime(new Date('2027-01-04T12:05:00Z'))
  await visibility(false)
  await expect(card).toContainText('Board not found')
  await expect(card).not.toContainText('DEMO')
  await expect(card.getByRole('link')).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`report gadgets fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { add, path } = await dashboard(page)
    await add('status-history', { boardId: 1 }, 1)
    await add('velocity', { boardId: 1 }, 2)
    await open(page, path, locale, theme)
    const card = page.getByRole('article').first()
    await card.scrollIntoViewIfNeeded()
    await card.locator('figure button').press('Enter')
    await expect(card.getByRole('table')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
