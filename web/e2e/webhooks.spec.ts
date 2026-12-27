import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'

// Each test has a server of its own, with the webhooks "Build server", which works, and "Team chat", which doesn't.
let server: ReturnType<typeof createMockServer>
test.beforeEach(({ page }) => answerWith(page, server = createMockServer()))

const hooks = '/people/webhooks'
const main = (page: Page) => page.getByRole('main')
const button = (page: Page, name: string) => main(page).getByRole('button', { name, exact: true })
/** The value beside a name in the list of settings. */
const setting = (page: Page, name: string) => main(page).locator('dl > div').filter({ has: page.getByText(name, { exact: true }) }).getByRole('definition')
const saved = (page: Page, method: string) => page.waitForRequest((r) => r.method() === method && r.url().includes('/rest/gidora/1/webhook'))

/** Changes what the server says about one webhook. */
async function pretend(page: Page, id: string, more: object) {
  await page.route('**/rest/gidora/1/webhook/' + id, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback()
    const reply = await server(new Request('http://localhost/rest/gidora/1/webhook/' + id))
    await route.fulfill({ json: { ...(await reply.json()), ...more } })
  })
}

test('adds a webhook with a random secret that is shown once', async ({ page }) => {
  await open(page, '/people')
  await main(page).getByRole('link', { name: 'Webhooks' }).click()
  await expect(main(page).getByRole('listitem').filter({ hasText: 'Team chat' })).toContainText('Nothing is arriving')
  await button(page, 'Add webhook').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('private projects')).toBeVisible()
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  await expect(dialog.getByLabel('Name *')).toBeFocused()
  await expect(dialog.getByText('Choose at least one event.')).toBeVisible()
  await dialog.getByLabel('Name *').fill('Reports')
  await dialog.getByLabel('Address *').fill('reports.example.com')
  await save.click()
  await expect(dialog.getByLabel('Address *')).toBeFocused()
  await dialog.getByLabel('Address *').fill('https://reports.example.com/hook')
  await save.click()
  await expect(dialog.getByRole('checkbox', { name: 'Issue created' })).toBeFocused()
  await dialog.getByRole('checkbox', { name: 'Issue created' }).check()
  await expect(dialog.getByRole('checkbox', { name: 'Issue created' })).toHaveAccessibleDescription('jira:issue_created')
  await dialog.getByRole('checkbox', { name: 'Sprint completed' }).check()
  await dialog.getByLabel('JQL query').fill('project =')
  await save.click()
  await expect(dialog.getByLabel('JQL query')).toHaveAttribute('aria-invalid', 'true')
  await dialog.getByLabel('JQL query').fill('project = DEMO')

  const request = saved(page, 'POST')
  await save.click()
  const body = (await request).postDataJSON()
  expect(body).toEqual({ name: 'Reports', url: 'https://reports.example.com/hook', events: ['jira:issue_created', 'sprint_closed'], jql: 'project = DEMO', secret: expect.stringMatching(/^[0-9a-f]{64}$/) })
  await expect(dialog.getByLabel('New secret')).toHaveValue(body.secret)
  await expect(dialog.getByLabel('New secret')).toBeFocused()
  await dialog.getByRole('button', { name: 'Close' }).last().click()

  await expect(page.getByRole('heading', { level: 1, name: 'Reports' })).toBeVisible()
  await expect(setting(page, 'Secret')).toContainText('signed with a secret')
  await expect(setting(page, 'JQL query')).toHaveText('project = DEMO')
  await expect(main(page).getByText('Nothing was sent in the past seven days')).toBeVisible()
  await page.reload()
  await expect(setting(page, 'Secret')).toContainText('signed with a secret')
  expect(await page.content()).not.toContain(body.secret)
})

test('adds a webhook with a secret of your own or without one', async ({ page }) => {
  await open(page, hooks)
  const dialog = page.getByRole('dialog')
  const fill = async (name: string, kind: string) => {
    await button(page, 'Add webhook').click()
    await dialog.getByLabel('Name *').fill(name)
    await dialog.getByLabel('Address *').fill('https://a.example.com')
    await dialog.getByRole('checkbox', { name: 'File added' }).check()
    await dialog.getByLabel('Secret', { exact: true }).selectOption({ label: kind })
  }
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await fill('Own', 'Enter my own')
  await dialog.getByLabel('Your secret').fill('short')
  await save.click()
  await expect(dialog.getByLabel('Your secret')).toBeFocused()
  await dialog.getByLabel('Your secret').fill('long enough for this')
  let request = saved(page, 'POST')
  await save.click()
  expect((await request).postDataJSON().secret).toBe('long enough for this')
  await expect(dialog).toBeHidden()
  await expect(setting(page, 'Secret')).toContainText('signed with a secret')

  await main(page).getByRole('link', { name: 'Webhooks' }).click()
  await fill('Without', 'Go without')
  request = saved(page, 'POST')
  await save.click()
  expect((await request).postDataJSON()).not.toHaveProperty('secret')
  await expect(setting(page, 'Secret')).toContainText('aren’t signed')
})

test('keeps what was typed when saving fails, and asks before discarding it', async ({ page }) => {
  await open(page, hooks)
  await button(page, 'Add webhook').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name *').fill('Reports')
  await dialog.getByLabel('Address *').fill('https://a.example.com')
  await dialog.getByRole('checkbox', { name: 'File added' }).check()
  await page.route('**/rest/gidora/1/webhook', (route) => route.abort(), { times: 1 })
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog.getByText('This could not be saved. Try again.')).toBeVisible()
  await expect(dialog.getByLabel('New secret')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await dialog.getByRole('button', { name: 'Keep editing' }).click()
  await expect(dialog.getByLabel('Name *')).toHaveValue('Reports')
})

test('edits only what was changed', async ({ page }) => {
  await open(page, hooks + '/1')
  await button(page, 'Edit webhook').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Secret', { exact: true })).toHaveCount(0)
  await dialog.getByLabel('Name *').fill('Builds')
  await dialog.getByRole('checkbox', { name: 'Issue deleted' }).uncheck()
  const request = saved(page, 'PUT')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  expect((await request).postDataJSON()).toEqual({ name: 'Builds', events: ['jira:issue_created', 'jira:issue_updated', 'project_updated'] })
  await expect(page.getByRole('heading', { level: 1, name: 'Builds' })).toBeVisible()
  await expect(button(page, 'Edit webhook')).toBeFocused()
})

test('tests a webhook and says what came of it', async ({ page }) => {
  await open(page, hooks + '/1')
  await button(page, 'Send test').click()
  await expect(main(page).getByText('The test arrived. The receiver answered with status 200.')).toBeVisible()
  const answers: [object, string][] = [
    [{ status: 401 }, 'Check the secret and the address.'], [{ status: 302 }, 'Enter the final address.'], [{ status: 404 }, 'It doesn’t know this address.'],
    [{ status: 503 }, 'Look at its log.'], [{ status: 422 }, 'It didn’t accept the event.'],
    [{ problem: 'address' }, 'GIDORA_WEBHOOK_NETWORKS'], [{ problem: 'certificate' }, 'certificate isn’t valid'],
    [{ problem: 'timeout' }, 'didn’t answer in time'], [{ problem: 'connection' }, 'Nothing accepts connections'],
  ]
  for (const [answer, text] of answers) {
    await page.route('**/webhook/1/test', (route) => route.fulfill({ json: { time: '2026-12-26T10:00:00Z', ...answer } }), { times: 1 })
    await button(page, 'Send test').click()
    await expect(main(page).getByRole('status').filter({ hasText: 'The test failed.' })).toContainText(text)
  }
})

test('turns a webhook off and on, and asks if events would be lost', async ({ page }) => {
  await open(page, hooks + '/1')
  await button(page, 'Turn off').click()
  await expect(main(page).getByText('Turned off', { exact: true })).toBeVisible()
  await expect(button(page, 'Turn on')).toBeFocused()
  await button(page, 'Send again').first().click()
  await expect(main(page).getByRole('alert').filter({ hasText: 'Turn on the webhook first.' })).toBeVisible()
  await button(page, 'Turn on').click()
  await expect(main(page).getByText('Turned on', { exact: true })).toBeVisible()

  await page.goto(hooks + '/2')
  await expect(main(page).getByText(/^Nothing has arrived since/)).toBeVisible()
  await button(page, 'Turn off').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('will never be sent: 2')).toBeVisible()
  await dialog.getByRole('button', { name: 'Turn off' }).click()
  await expect(dialog).toBeHidden()
  await expect(setting(page, 'Waiting events')).toHaveText('0')
})

test('explains why a webhook stopped', async ({ page }) => {
  await pretend(page, '1', { state: 'unreachable', active: false })
  await open(page, hooks + '/1')
  await expect(main(page).getByText(/^Nothing arrived for three days/)).toBeVisible()
  await pretend(page, '1', { state: 'invalidQuery', active: false, queryProblem: 'The project GONE was not found.' })
  await page.reload()
  await expect(main(page).getByText('The project GONE was not found.')).toBeVisible()
  await page.route('**/webhook/1', (route) => route.request().method() === 'PUT'
    ? route.fulfill({ status: 400, json: { errorMessages: [], errors: { jql: 'The project GONE is missing.' } } }) : route.fallback())
  await button(page, 'Turn on').click()
  await expect(main(page).getByRole('alert').filter({ hasText: 'Edit the webhook first.' })).toContainText('The project GONE is missing.')
})

test('takes over a webhook whose owner lost their rights', async ({ page }) => {
  await pretend(page, '1', { state: 'ownerLost', owner: { accountId: 'user-mei', displayName: 'Mei Tanaka' } })
  await open(page, hooks + '/1')
  await expect(main(page).getByText(/Mei Tanaka.* is no longer an active server administrator/)).toBeVisible()
  const request = saved(page, 'PUT')
  await button(page, 'Take over').click()
  expect((await request).postDataJSON()).toEqual({ takeOver: true })
  await expect(main(page).getByText('Turned on', { exact: true })).toBeVisible()
  await expect(setting(page, 'Owner')).toContainText('Ada Bello')
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
})

test('replaces, removes and adds a secret', async ({ page }) => {
  await open(page, hooks + '/1')
  const dialog = page.getByRole('dialog')
  await button(page, 'Replace secret').click()
  await expect(dialog.getByText('stops working at once')).toBeVisible()
  const request = saved(page, 'PUT')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  const { secret, ...rest } = (await request).postDataJSON()
  expect(rest).toEqual({})
  await expect(dialog.getByLabel('New secret')).toHaveValue(secret)
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await button(page, 'Replace secret').click()
  await expect(dialog.getByLabel('New secret')).toHaveCount(0)
  await page.keyboard.press('Escape')

  await button(page, 'Remove secret').click()
  await dialog.getByRole('button', { name: 'Remove secret' }).click()
  await expect(dialog).toBeHidden()
  await expect(setting(page, 'Secret')).toContainText('aren’t signed')
  await expect(button(page, 'Remove secret')).toHaveCount(0)
  await button(page, 'Add secret').click()
  await dialog.getByLabel('Secret', { exact: true }).selectOption({ label: 'Enter my own' })
  await dialog.getByLabel('Your secret').fill('long enough for this')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(setting(page, 'Secret')).toContainText('signed with a secret')
})

test('deletes a webhook', async ({ page }) => {
  await open(page, hooks + '/2')
  await button(page, 'Delete').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('Team chat')).toBeVisible()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Webhooks' })).toBeVisible()
  await expect(main(page).getByRole('listitem').filter({ hasText: 'Build server' })).toBeVisible()
  await expect(main(page).getByText('Team chat')).toHaveCount(0)
  await page.goto(hooks + '/2')
  await expect(page.getByRole('heading', { level: 1, name: 'Page not found' })).toBeVisible()
})

test('shows deliveries and sends one again', async ({ page }) => {
  await open(page, hooks + '/1')
  const rows = main(page).locator('ol > li')
  await expect(rows).toHaveCount(5)
  await expect(rows.nth(0).getByRole('link', { name: 'DEMO-1' })).toHaveAttribute('href', '/browse/DEMO-1')
  // What was deleted has no name and can't be sent again.
  await expect(rows.nth(1)).toContainText('no longer available (ID 999)')
  await expect(rows.nth(1).getByRole('button')).toHaveCount(0)
  await expect(rows.nth(2)).toContainText('status 404')
  await expect(rows.nth(3)).toContainText('Try 2')
  await expect(rows.nth(4)).toContainText('didn’t answer in time')
  await expect(rows.nth(4).getByRole('button')).toHaveCount(0)

  await rows.nth(2).getByRole('button', { name: 'Send again' }).click()
  await expect(rows).toHaveCount(6)
  await expect(main(page).getByText('The event is waiting again and will be sent soon.')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Recent deliveries' })).toBeFocused()
  await expect(rows.nth(0)).toContainText('Try 2')

  for (const [reason, text] of [['gone', 'There is nothing left to send.'], ['waiting', 'still waiting'], ['jql', 'no longer works'], ['owner', 'Take over the webhook first.']]) {
    await page.route('**/deliveries/*/send', (route) => route.fulfill({ status: 409, json: { errorMessages: [], errors: { [reason!]: 'No.' } } }), { times: 1 })
    await rows.nth(0).getByRole('button', { name: 'Send again' }).click()
    await expect(rows.nth(0).getByRole('alert')).toContainText(text!)
  }

  await page.goto(hooks + '/2')
  await expect(main(page).getByText('Gidora will try this again.')).toBeVisible()
  await expect(button(page, 'Send again')).toHaveCount(0)
})

test('loads more deliveries and recovers from failures', async ({ page }) => {
  const all = Array.from({ length: 25 }, (_, i) => ({ id: String(100 - i), identifier: `id-${100 - i}`, event: 'project_updated', about: { type: 'project', id: '10000', name: `Project ${100 - i}` },
    happened: '2026-12-26T10:00:00Z', time: '2026-12-26T10:00:00Z', milliseconds: 5, attempt: 1, status: 200, waiting: false, again: true }))
  let broken = true
  await page.route('**/webhook/1/deliveries?*', (route) => {
    if (broken) return route.abort()
    const startAt = Number(new URL(route.request().url()).searchParams.get('startAt'))
    return route.fulfill({ json: { values: all.slice(startAt, startAt + 20), startAt, maxResults: 20, total: 25, isLast: startAt > 0 } })
  })
  await open(page, hooks + '/1')
  await expect(main(page).getByText('Something went wrong')).toBeVisible()
  broken = false
  await button(page, 'Try again').click()
  await expect(main(page).getByText('Project 81')).toBeVisible()
  await button(page, 'Show more').click()
  await expect(main(page).getByText('Project 76')).toBeVisible()
  await expect(main(page).getByRole('listitem').filter({ hasText: 'Project 80' })).toBeFocused()
  await expect(button(page, 'Show more')).toHaveCount(0)
})

test('says when webhooks could not be loaded or there are none', async ({ page }) => {
  await page.route('**/rest/gidora/1/webhook', (route) => route.abort(), { times: 1 })
  await open(page, hooks)
  await expect(main(page).getByText('Something went wrong')).toBeVisible()
  await page.route('**/rest/gidora/1/webhook', (route) => route.fulfill({ json: [] }))
  await button(page, 'Try again').click()
  await expect(main(page).getByText('No webhooks yet')).toBeVisible()
})

test('is only for administrators', async ({ page }) => {
  await page.route('**/rest/gidora/1/session', async (route) => {
    const reply = await (await page.request.get('/rest/gidora/1/session')).json()
    await route.fulfill({ json: { ...reply, administrator: false } })
  })
  await open(page, hooks + '/1')
  await expect(page).toHaveURL('/')
})

for (const [locale, theme, add, edit] of [
  ['en', 'dark', 'Add webhook', 'Edit webhook'], ['de', 'light', 'Webhook hinzufügen', 'Webhook bearbeiten'], ['he', 'light', 'הוספת חיבור', 'עריכת חיבור'],
] as const) {
  test('webhooks fit and are accessible in ' + locale, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      const box = page.getByRole('dialog')
      if (await box.isVisible()) expect(await box.evaluate((d) => Math.max(...[d, ...d.children].map((e) => e.scrollWidth - e.clientWidth)))).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, hooks, locale, theme)
    await expect(main(page).getByRole('listitem').first()).toBeVisible()
    await fits()
    await main(page).getByRole('button', { name: add }).click()
    await expect(page.getByRole('dialog').getByRole('checkbox').first()).toBeVisible()
    await fits()
    await open(page, hooks + '/2', locale, theme)
    await expect(main(page).locator('ol > li').first()).toBeVisible()
    await fits()
    await main(page).getByRole('button', { name: edit }).click()
    await expect(page.getByRole('dialog').getByRole('checkbox').first()).toBeVisible()
    await fits()
  })
}
