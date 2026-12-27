import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, newIssue, open } from './helpers'

const base = '/rest/api/3/dashboard'
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const dialog = (page: Page) => page.getByRole('dialog')
// Titles in the names of menus are kept apart from the text around them.
const menu = (page: Page, title: string) => button(page, `Actions for \u2068${title}\u2069`)
const gadget = (page: Page, title: string) => page.getByRole('article', { name: title, exact: true })
const titles = (page: Page) => page.getByRole('article').getByRole('heading', { level: 2 })
async function choose(page: Page, from: ReturnType<typeof button>, action: string) {
  await from.click()
  await page.getByRole('menuitem', { name: action, exact: true }).click()
}

type Part = { moduleKey: string; title?: string; column?: number; config?: object }
/** Adds a dashboard, each part at the end of its column. */
async function newDashboard(request: APIRequestContext, name: string, parts: Part[] = []) {
  const made = await request.post(base, { data: { name, sharePermissions: [], editPermissions: [] } })
  expect(made.status(), await made.text()).toBe(200)
  const { id } = await made.json()
  const rows = [0, 0, 0]
  for (const { column = 0, config, ...part } of parts) {
    const reply = await request.post(`${base}/${id}/gadget`, { data: { ...part, position: { column, row: rows[column]!++ } } })
    expect(reply.status(), await reply.text()).toBe(200)
    if (config) expect((await request.put(`${base}/${id}/items/${(await reply.json()).id}/properties/config`, { data: config })).status()).toBe(201)
  }
  return String(id)
}
const text = (title: string, column = 0): Part => ({ moduleKey: 'gidora:text', title, column, config: { text: `About ${title}` } })

test('create, rename, star, copy and delete a dashboard', async ({ page }) => {
  const name = 'Board of ' + await newIssue(page.request)
  await open(page, '/dashboards')
  await button(page, 'Create dashboard').click()
  await button(page, 'Create').click()
  await expect(dialog(page).getByText('Enter a name of up to 255 characters.')).toBeVisible()
  await dialog(page).getByLabel('Name').fill(name)
  await button(page, 'Create').click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(name)
  await expect(page.getByText('This dashboard is still empty')).toBeVisible()
  await choose(page, button(page, 'Dashboard actions'), 'Edit name and description')
  await dialog(page).getByLabel('Description').fill('For each morning')
  await dialog(page).getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByText('For each morning')).toBeVisible()
  await button(page, 'Star').click()
  await expect(button(page, 'Remove star')).toBeVisible()

  await choose(page, button(page, 'Dashboard actions'), 'Copy dashboard')
  await dialog(page).getByLabel('Name').fill(name)
  await button(page, 'Copy').click()
  await expect(dialog(page).getByText(/already have a dashboard/)).toBeVisible()
  await dialog(page).getByLabel('Name').fill(name + ' copy')
  await button(page, 'Copy').click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(name + ' copy')
  await choose(page, button(page, 'Dashboard actions'), 'Delete dashboard')
  await dialog(page).getByRole('button', { name: 'Delete dashboard', exact: true }).click()
  await expect(page).toHaveURL(/\/dashboards$/)

  await page.getByLabel('Find by dashboard name').fill(name)
  const links = page.getByRole('main').getByRole('listitem').getByRole('link')
  await expect(links).toHaveText([name])
  await page.getByLabel('Show', { exact: true }).selectOption('Starred')
  await expect(page).toHaveURL(/show=starred/)
  await expect(links).toHaveText([name])
  await page.getByLabel('Show', { exact: true }).selectOption('Shared with me')
  await expect(page.getByText('No dashboards found')).toBeVisible()
})

test('add gadgets that show a filter, numbers and a text', async ({ page }) => {
  const key = await newIssue(page.request, { labels: ['red"wine"', 'blue'] })
  const project = key.split('-')[0]!
  const filter = await page.request.post('/rest/api/3/filter', { data: { name: project, jql: `project = ${project}` } })
  expect(filter.status()).toBe(200)
  await open(page, '/dashboards/' + await newDashboard(page.request, project))
  const save = dialog(page).getByRole('button', { name: 'Save', exact: true })

  await button(page, 'Add gadget').click()
  await save.click()
  await expect(dialog(page).getByText('Choose a filter.')).toBeVisible()
  await expect(dialog(page).getByLabel('Filter', { exact: true })).toBeFocused()
  await dialog(page).getByLabel('Filter', { exact: true }).selectOption(project)
  await dialog(page).getByLabel('Labels').check()
  await save.click()
  const results = gadget(page, 'Filter results')
  await expect(results.getByRole('heading')).toBeFocused()
  await expect(results.getByRole('link', { name: new RegExp(key) })).toBeVisible()
  await expect(results.getByText('blue', { exact: true })).toBeVisible()

  await button(page, 'Add gadget').click()
  await dialog(page).getByLabel('Gadget', { exact: true }).selectOption('Issues by field')
  await dialog(page).getByLabel('Filter', { exact: true }).selectOption(project)
  await dialog(page).getByLabel('Field', { exact: true }).selectOption('Labels')
  await save.click()
  const counts = gadget(page, 'Issues by field')
  await expect(counts.getByRole('listitem').filter({ hasText: 'wine' })).toContainText('1')

  await button(page, 'Add gadget').click()
  await dialog(page).getByLabel('Gadget', { exact: true }).selectOption('Text')
  await dialog(page).getByLabel('Title').fill('Notes')
  await dialog(page).getByLabel('Text', { exact: true }).fill('<b>Hello</b>')
  await save.click()
  await expect(gadget(page, 'Notes').getByText('<b>Hello</b>')).toBeVisible()

  await counts.getByRole('link', { name: 'red"wine"' }).click()
  await expect(page).toHaveURL(/\/search\?jql=/)
  await expect(page.getByRole('link', { name: new RegExp(key) }).filter({ visible: true }).first()).toBeVisible()
})

test('move and remove gadgets by keyboard', async ({ page, isMobile }) => {
  const id = await newDashboard(page.request, await newIssue(page.request), [text('One'), text('Two'), text('Three', 1)])
  await open(page, '/dashboards/' + id)
  await expect(titles(page)).toHaveText(['One', 'Two', 'Three'])
  await menu(page, 'One').focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('menuitem', { name: 'Move up' })).toHaveCount(0)
  await page.keyboard.press('ArrowDown')
  await expect(page.getByRole('menuitem', { name: 'Move down' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(titles(page)).toHaveText(['Two', 'One', 'Three'])
  await expect(menu(page, 'One')).toBeFocused()
  const place = page.getByRole('status').filter({ hasText: 'Moved' })
  if (isMobile) {
    await expect(place).toContainText('position 2 of 3')
    // One column on a phone: down goes on into the next one.
    await choose(page, menu(page, 'One'), 'Move down')
    await expect(titles(page)).toHaveText(['Two', 'Three', 'One'])
  } else {
    await expect(place).toContainText('column 1, position 2 of 2')
    await choose(page, menu(page, 'One'), 'Move to the next column')
    await expect(titles(page)).toHaveText(['Two', 'Three', 'One'])
    await expect(place).toContainText('column 2, position 2 of 2')
  }
  await expect(menu(page, 'One')).toBeFocused()
  await page.reload()
  await expect(titles(page)).toHaveText(['Two', 'Three', 'One'])

  await choose(page, menu(page, 'Three'), 'Remove gadget')
  await dialog(page).getByRole('button', { name: 'Remove gadget' }).click()
  await expect(titles(page)).toHaveText(['Two', 'One'])
  await expect(gadget(page, 'One').getByRole('heading')).toBeFocused()
})

test('share a dashboard and stop again', async ({ page }) => {
  await open(page, '/dashboards/' + await newDashboard(page.request, await newIssue(page.request)))
  await choose(page, button(page, 'Dashboard actions'), 'Share')
  await expect(dialog(page).getByText('Only you can see this dashboard.')).toBeVisible()
  await dialog(page).getByLabel('Share with').selectOption('Everyone signed in')
  await dialog(page).getByRole('button', { name: 'Share', exact: true }).click()
  await expect(dialog(page).getByRole('listitem')).toContainText('Everyone signed in')
  await button(page, 'Stop sharing').click()
  await expect(dialog(page).getByText('Only you can see this dashboard.')).toBeVisible()
})

test('one gadget fails and is tried again without the others', async ({ page }) => {
  const id = await newDashboard(page.request, await newIssue(page.request), [text('Notes'), { moduleKey: 'gidora:field-counts', title: 'Numbers' }, { moduleKey: 'gidora:velocity' }])
  let calls = 0
  await page.route('**/rest/gidora/1/issue-counts', (route) => ++calls === 1 ? route.abort() : route.continue())
  await open(page, '/dashboards/' + id)
  const numbers = gadget(page, 'Numbers')
  await expect(gadget(page, 'Notes').getByText('About Notes')).toBeVisible()
  await gadget(page, 'Velocity').scrollIntoViewIfNeeded()
  await expect(gadget(page, 'Velocity').getByText('This gadget isn’t set up yet')).toBeVisible()
  await numbers.getByRole('button', { name: 'Try again' }).click()
  await expect(numbers.getByRole('link', { name: 'To Do', exact: true })).toBeVisible()
  await expect(numbers.getByRole('heading')).toBeFocused()
})

test('many gadgets load a few at a time', async ({ page }) => {
  const id = await newDashboard(page.request, await newIssue(page.request), Array.from({ length: 12 }, (_, i) => text(`Text ${i}`)))
  const waiting: (() => void)[] = []
  let most = 0
  await page.route('**/properties/config', async (route) => {
    await new Promise<void>((resolve) => { most = Math.max(most, waiting.push(resolve)) })
    await route.continue()
  })
  await open(page, '/dashboards/' + id)
  for (let done = 0; done < 12; done++) {
    await gadget(page, `Text ${done}`).scrollIntoViewIfNeeded()
    await expect.poll(() => waiting.length).toBeGreaterThan(0)
    waiting.shift()!()
  }
  await expect(page.getByText(/^About Text/)).toHaveCount(12)
  expect(most).toBeLessThanOrEqual(3)
})

test('a reader sees no controls and nothing of a hidden filter', async ({ page }) => {
  const server = createMockServer()
  const send = (method: string, path: string, body?: object) => server(new Request('http://127.0.0.1:8080' + path, { method, body: body && JSON.stringify(body) }))
  const { id: filter } = await (await send('POST', '/rest/api/3/filter', { name: 'Secret plans', jql: 'project = DEMO', sharePermissions: [] })).json()
  const { id } = await (await send('POST', base + '/51000/gadget', { moduleKey: 'gidora:filter-results' })).json()
  await send('PUT', `${base}/51000/items/${id}/properties/config`, { filterId: filter })
  const report = await (await send('POST', base + '/51000/gadget', { moduleKey: 'gidora:created-finished' })).json()
  await send('PUT', `${base}/51000/items/${report.id}/properties/config`, { filterId: filter })
  expect((await send('PUT', base + '/51000', { name: 'Team', sharePermissions: [{ type: 'loggedin' }], editPermissions: [] })).status).toBe(200)
  await send('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
  await answerWith(page, server)

  await open(page, '/dashboards/51000')
  await expect(gadget(page, 'Filter results').getByText('You can’t see this filter')).toBeVisible()
  const progress = gadget(page, 'Created and finished issues')
  await progress.scrollIntoViewIfNeeded()
  await expect(progress.getByText('You can’t see this filter')).toBeVisible()
  await expect(progress.getByRole('link')).toHaveCount(0)
  await expect(progress.getByText(/Edit the gadget/)).toHaveCount(0)
  await expect(page.getByText('Secret plans')).toHaveCount(0)
  await expect(button(page, 'Add gadget')).toHaveCount(0)
  await expect(menu(page, 'Text')).toHaveCount(0)
  await button(page, 'Dashboard actions').click()
  await expect(page.getByRole('menuitem')).toHaveText(['Copy dashboard', 'Use as my home page'])
})

test('a dashboard on the home page, and the usual one without it', async ({ page }) => {
  const server = createMockServer()
  await answerWith(page, server)
  await open(page, '/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home')
  await expect(gadget(page, 'Recently changed issues').getByRole('link').first()).toBeVisible()
  await expect(gadget(page, 'My open issues').getByText('Loading…')).toHaveCount(0)
  await page.getByRole('link', { name: 'Find dashboards' }).click()
  await page.getByRole('link', { name: 'Overview' }).click()
  await choose(page, button(page, 'Dashboard actions'), 'Use as my home page')
  await expect(page.getByText('This dashboard is now your home page.')).toBeVisible()
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Overview')
  await expect(page.getByText('Notes')).toBeVisible()
  await page.getByRole('link', { name: 'Open the dashboard' }).click()
  await choose(page, button(page, 'Dashboard actions'), 'Delete dashboard')
  await dialog(page).getByRole('button', { name: 'Delete dashboard', exact: true }).click()
  await expect(page).toHaveURL(/\/dashboards$/)
  await page.goto('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home')
})

test('a missing dashboard says so', async ({ page }) => {
  await open(page, '/dashboards/999999999')
  await expect(page.getByText('Dashboard not found')).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`dashboards fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = await newIssue(page.request, { labels: ['l'.repeat(80)] })
    const long = key + 'x'.repeat(200)
    const id = await newDashboard(page.request, long, [
      { ...text(long), config: { text: long } }, { moduleKey: 'gidora:field-counts', column: 1, config: { field: 'labels', values: 50 } },
      { moduleKey: 'gidora:field-counts', column: 1 }, { moduleKey: 'gidora:my-issues', column: 2 }, { moduleKey: 'gidora:velocity', column: 2 },
    ])
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, '/dashboards/' + id, locale, theme)
    await expect(page.getByRole('article')).toHaveCount(5)
    await expect(page.locator('article[aria-busy=true]')).toHaveCount(0)
    await check()
    await page.getByRole('article').first().locator('[aria-haspopup=menu]').click()
    await expect(page.getByRole('menu')).toBeVisible()
    await check()
    await page.getByRole('menuitem').first().click()
    await expect(page.locator('#gadget-form')).toBeVisible()
    await check()
    await page.goto('/dashboards?q=' + key)
    await expect(page.locator('main li').first()).toBeVisible()
    await check()
    await page.goto('/')
    await expect(page.locator('main article[aria-busy=false]')).toHaveCount(2)
    await check()
  })
}
