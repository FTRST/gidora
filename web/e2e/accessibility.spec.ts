import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Locator, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

// The other specs check their pages in dark English and light German and
// Hebrew. These are the other themes, the dialogs, and where the focus goes.
const looks = [['en', 'light'], ['he', 'dark']] as const

async function check(page: Page) {
  // Not on by default: targets of at least 24 by 24 pixels.
  const axe = new AxeBuilder({ page }).options({ rules: { 'target-size': { enabled: true } } })
  expect((await axe.analyze()).violations).toEqual([])
}
const button = (page: Page | Locator, name: string) => page.getByRole('button', { name, exact: true })
const dialog = (page: Page) => page.locator('dialog[open]')
const people = (from: number, to: number) => Array.from({ length: to - from }, (_, n) => ({
  user: { accountId: `p${from + n}`, displayName: `Person ${from + n}`, emailAddress: `p${from + n}@example.com`, active: true }, administrator: false,
}))

/** Pages by address, with something to wait for. KEY is an issue, PROJECT its project. */
const pages: [string, string][] = [
  ['/', 'main a'],
  ['/projects', 'main li'],
  ['/projects/PROJECT', 'main section li:visible'],
  ['/board?project=PROJECT', '[data-card]'],
  ['/projects/PROJECT/columns', 'main li'],
  ['/backlog?project=PROJECT', 'main [role=status] p'],
  ['/browse/KEY', '[data-add]'],
  ['/browse/KEY?activity=history', 'ol > li'],
  ['/search?jql=project%3DPROJECT', '[data-result]:visible'],
  ['/people', 'main li'],
  ['/account', 'main section'],
  ['/password', 'main input'],
  ['/components', 'main input'],
  ['/no/such/page', 'main [role=status] p'],
]
for (const [locale, theme] of looks) {
  for (const [path, content] of pages) {
    test(`${path} in ${locale}, ${theme} passes accessibility checks`, async ({ page }) => {
      const key = await newIssue(page.request)
      await open(page, path.replace('KEY', key).replace('PROJECT', key.split('-')[0]!), locale, theme)
      await page.locator(content).first().waitFor()
      await check(page)
    })
  }
}

/** Dialogs by page, with the button that opens them. */
const dialogs: [string, string, string][] = [
  ['new project', '/projects', 'main button'],
  ['new member', '/projects/PROJECT', 'main section:has([id^="member-"]) > button'],
  ['move', '/board?project=PROJECT', '[data-drag]'],
  ['new filter', '/search', 'main button[aria-expanded] + button'],
  ['new person', '/people', 'main button'],
  ['new token', '/account', 'main section h2 + button:visible'],
]
for (const [locale, theme] of looks) {
  for (const [name, path, opener] of dialogs) {
    test(`the ${name} dialog in ${locale}, ${theme} passes accessibility checks`, async ({ page }) => {
      const key = await newIssue(page.request)
      await open(page, path.replace('PROJECT', key.split('-')[0]!), locale, theme)
      await page.locator(opener).first().click()
      await expect(dialog(page).locator('input, select').first()).toBeVisible()
      await expect(dialog(page).getByRole('status')).toHaveCount(0) // still loading
      await check(page)
      const text = dialog(page).locator('input')
      if (await text.count()) {
        await text.first().fill('x')
        await page.keyboard.press('Escape')
        await expect(dialog(page).locator('[data-keep]')).toBeFocused()
        await check(page)
      }
    })
  }
}

test('Escape never throws away what was typed', async ({ page }) => {
  await open(page, '/projects')
  await button(page, 'Create project').first().click()
  const name = dialog(page).getByLabel('Name')
  await name.fill('Demo shop')
  await page.keyboard.press('Escape')
  await expect(button(page, 'Keep editing')).toBeFocused()
  // Browsers let a page stop only the first Escape.
  for (let n = 0; n < 3; n++) await page.keyboard.press('Escape')
  await expect(button(page, 'Keep editing')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(name).toBeFocused()
  await expect(name).toHaveValue('Demo shop')
})

test('a dialog without fields reads out its text', async ({ page }) => {
  await open(page, '/account')
  await button(page, 'Create API token').first().click()
  await dialog(page).getByLabel('Name').fill('Laptop')
  await page.keyboard.press('Enter')
  // The X is there from the start, the other one once the token is made.
  await expect(dialog(page).getByRole('button', { name: 'Close' })).toHaveCount(2)
  await dialog(page).getByRole('button', { name: 'Close' }).last().click()
  const token = page.getByRole('listitem').filter({ hasText: 'Laptop' }).first()
  await button(token, 'Delete').click()
  await expect(page.getByRole('dialog')).toHaveAccessibleDescription(/Laptop/)
  await button(dialog(page), 'Delete').click()
  await expect(dialog(page)).toHaveCount(0)
  await expect(button(page, 'Create API token')).toBeFocused()
})

test('in a very low window a whole dialog scrolls', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 256 }) // 1280 by 1024 at 400%
  await open(page, `/browse/${await newIssue(page.request)}`)
  await button(page, 'Edit all').click()
  await expect(dialog(page).getByLabel('Type')).toBeFocused()
  const sizes = await dialog(page).evaluate((d) => ({ inner: d.scrollHeight, outer: d.clientHeight, sideways: d.scrollWidth - d.clientWidth }))
  expect(sizes.inner).toBeGreaterThan(sizes.outer)
  expect(sizes.sideways).toBeLessThanOrEqual(0)
})

test('skipping to the page keeps a password link', async ({ page }) => {
  await open(page, '/password#secret')
  await page.getByRole('link', { name: 'Skip to the page' }).press('Enter')
  await expect(page.locator('main')).toBeFocused()
  await expect(page).toHaveURL('/password#secret')
  await button(page, 'Save').press('Enter')
  await expect(page.getByLabel('New password')).toBeFocused()
})

test('people stay on the page while more are loading, and the first new one gets the focus', async ({ page }) => {
  let answer = () => {}
  const held = new Promise<void>((resolve) => (answer = resolve))
  await page.route('**/rest/gidora/1/people?*', async (route) => {
    const more = new URL(route.request().url()).searchParams.get('startAt') === '20'
    if (more) await held
    await route.fulfill({ json: more ? people(20, 25) : people(0, 21) })
  })
  await open(page, '/people')
  const rows = page.locator('main li')
  await expect(rows).toHaveCount(20)
  const asked = page.waitForRequest(/startAt=20/)
  await button(page, 'Show more').press('Enter')
  await asked
  await expect(rows).toHaveCount(20)
  await expect(button(page, 'Show more')).toBeFocused()
  answer()
  await expect(rows).toHaveCount(25)
  await expect(rows.nth(20)).toBeFocused()
})

test('buttons for people say whose they are and keep the focus', async ({ page }) => {
  const [person] = people(1, 2)
  await page.route('**/rest/gidora/1/people?*', (route) => route.fulfill({ json: [person] }))
  await page.route('**/rest/gidora/1/people/p1', (route) => route.fulfill({ status: 204 }))
  await open(page, '/people')
  await expect(button(page, 'Deactivate')).toHaveAccessibleDescription('Person 1 p1@example.com')
  await button(page, 'Deactivate').press('Enter')
  await button(dialog(page), 'Deactivate').press('Enter')
  await expect(button(page, 'Reactivate')).toBeFocused()
})

test('the focus stays with the members when one changes or goes', async ({ page }) => {
  const project = (await newIssue(page.request)).split('-')[0]!
  const email = `mei-${crypto.randomUUID()}@example.com`
  expect((await page.request.post('/rest/gidora/1/people', { data: { name: 'Mei Tanaka', email, administrator: false } })).ok()).toBe(true)
  const [person] = await (await page.request.get('/rest/gidora/1/people?query=' + email)).json()
  expect((await page.request.put(`/rest/gidora/1/project/${project}/member/${person.user.accountId}?role=Member`)).ok()).toBe(true)
  await open(page, `/projects/${project}`)
  await expect(button(page, 'Change role')).toHaveAccessibleDescription('Mei Tanaka')
  await button(page, 'Change role').press('Enter')
  await dialog(page).getByLabel('Project role').selectOption('Viewer')
  await button(dialog(page), 'Change role').press('Enter')
  await expect(page.getByText(/Mei Tanaka · Viewer/)).toBeVisible()
  await expect(button(page, 'Change role')).toBeFocused()
  await button(page, 'Remove from project').press('Enter')
  await button(dialog(page), 'Remove from project').press('Enter')
  await expect(page.getByRole('listitem').filter({ hasText: 'Mei Tanaka' })).toHaveCount(0)
  await expect(button(page, 'Add member')).toBeFocused()
})

test('trying again moves the focus to the heading', async ({ page }) => {
  await page.route('**/rest/api/3/project/search?*', (route) => route.abort())
  await open(page, '/projects')
  await expect(page.getByRole('status').filter({ hasText: 'Something went wrong' })).toBeVisible()
  await page.unroute('**/rest/api/3/project/search?*')
  await button(page, 'Try again').press('Enter')
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
})

test('searching keeps the focus where it was', async ({ page, isMobile }) => {
  await open(page, '/search?jql=' + encodeURIComponent('type = Bug OR NOT status = Done'))
  const box = page.getByRole('combobox', { name: 'JQL query' })
  await box.fill('type = Bug')
  await box.press('Enter')
  await expect(page).toHaveURL(/jql=type(\+|%20)=(\+|%20)Bug$/)
  await expect(page.getByText(/Showing \d+ of/)).toBeVisible()
  await expect(box).toBeFocused()
  if (isMobile) return // Only the table has buttons for sorting.
  await newIssue(page.request)
  await page.reload()
  await button(page, 'Updated').press('Enter')
  await expect(page).toHaveURL(/ORDER/)
  await expect(page.getByRole('button', { name: 'Updated' })).toBeFocused()
})

test('only the open filter is the current one, and the focus stays when it goes', async ({ page }) => {
  const ids: string[] = []
  const name = `Filter ${crypto.randomUUID()}`
  for (const n of [1, 2]) {
    const reply = await page.request.post('/rest/api/3/filter', { data: { name: `${name} ${n}`, jql: 'type = Bug' } })
    ids.push((await reply.json()).id)
  }
  await open(page, `/search?filter=${ids[0]}`)
  const all = page.getByRole('button', { name: /^Saved filters/ })
  await all.press('Enter')
  await expect(page.getByRole('link', { name: `${name} 1` })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('link', { name: `${name} 2` })).toHaveAttribute('aria-current', 'false')
  await page.getByRole('link', { name: `${name} 2` }).press('Enter')
  await expect(page).toHaveURL(`/search?filter=${ids[1]}`)
  await expect(all).toBeFocused()
  await button(page, 'Delete').press('Enter')
  await button(dialog(page), 'Delete').press('Enter')
  await expect(page).toHaveURL(/search\?jql=/)
  await expect(all).toBeFocused()
})

test('forced colors still show what is chosen', async ({ page }) => {
  await page.emulateMedia({ forcedColors: 'active' })
  await open(page, `/browse/${await newIssue(page.request)}`)
  const background = (name: string) => button(page, name).evaluate((e) => getComputedStyle(e).backgroundColor)
  await expect(button(page, 'Comments')).toHaveAttribute('aria-pressed', 'true')
  expect(await background('Comments')).not.toBe(await background('History'))
})
