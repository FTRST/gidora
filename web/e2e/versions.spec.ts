import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { answerWith, newIssue, open } from './helpers'

const main = (page: Page) => page.getByRole('main')
const dialog = (page: Page) => page.getByRole('dialog')
const item = (page: Page, name: string) => main(page).getByRole('listitem').filter({ has: page.getByRole('heading', { name, exact: true }) })
const names = (page: Page) => main(page).getByRole('listitem').getByRole('heading')
const field = (page: Page) => page.getByRole('button', { name: 'Edit: Fix versions' })
const projectOf = (issue: string) => issue.split('-')[0]!

/** Adds a version and returns its ID. */
async function add(request: APIRequestContext, project: string, name: string, more: object = {}) {
  const reply = await request.post('/rest/api/3/version', { data: { project, name, ...more } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).id as string
}
const have = async (request: APIRequestContext, issue: string, fields: Record<string, string[]>) => {
  const data = { fields: Object.fromEntries(Object.entries(fields).map(([key, ids]) => [key, ids.map((id) => ({ id }))])) }
  expect((await request.put('/rest/api/3/issue/' + issue, { data })).status()).toBe(204)
}

test('plan versions, and put them in order', async ({ page }) => {
  const project = projectOf(await newIssue(page.request))
  await open(page, `/projects/${project}`)
  await main(page).getByRole('link', { name: 'Versions' }).click()
  await expect(main(page).getByText('No versions yet')).toBeVisible()

  await page.getByRole('button', { name: 'Add version' }).click()
  const name = dialog(page).getByLabel('Name *')
  const save = dialog(page).getByRole('button', { name: 'Save' })
  await save.click()
  await expect(name).toHaveAttribute('aria-invalid', 'true')
  await expect(name).toBeFocused()
  await name.fill('1.0')
  await dialog(page).getByLabel('Description').fill('The first one')
  await dialog(page).getByLabel('Start date').fill('2027-03-01')
  const release = dialog(page).getByLabel('Release date')
  await release.fill('2027-02-01')
  await save.click()
  await expect(release).toHaveAccessibleDescription(/can’t be before/)
  await release.fill('2027-03-31')
  await save.click()
  await expect(dialog(page)).toBeHidden()
  await expect(item(page, '1.0')).toContainText('The first one')
  await expect(item(page, '1.0')).toContainText(/Release date\s*Mar 31, 2027/)

  await page.getByRole('button', { name: 'Add version' }).click()
  await name.fill('1.0')
  await save.click()
  await expect(name).toHaveAccessibleDescription(/has this name/)
  await name.fill('2.0')
  await release.fill('2020-01-31')
  await save.click()
  await expect(dialog(page)).toBeHidden()
  await expect(item(page, '2.0')).toContainText('The release date has passed.')

  await expect(names(page)).toHaveText(['1.0', '2.0'])
  await item(page, '2.0').getByRole('button', { name: 'Move up' }).click()
  await expect(names(page)).toHaveText(['2.0', '1.0'])
  // The button is gone from the first one, so its name gets the focus.
  await expect(item(page, '2.0').getByRole('heading')).toBeFocused()
  await expect(main(page).getByRole('status')).toHaveText('2.0 is now number 1')
  await item(page, '2.0').getByRole('button', { name: 'Archive' }).click()
  await expect(names(page)).toHaveText(['1.0'])
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
  await main(page).getByLabel('Show versions').selectOption('Archived')
  await expect(page).toHaveURL(/status=archived/)
  await item(page, '2.0').getByRole('button', { name: 'Restore from archive' }).click()
  await expect(main(page).getByText('No versions in this list')).toBeVisible()
})

test('release a version, and move what isn’t finished', async ({ page }) => {
  const issue = await newIssue(page.request)
  const project = projectOf(issue)
  const one = await add(page.request, project, '1.0')
  await add(page.request, project, '2.0')
  await have(page.request, issue, { fixVersions: [one], versions: [one] })
  await open(page, `/projects/${project}/versions`)
  await expect(item(page, '1.0')).toContainText('Finished: 0. In progress: 0. To do: 1.')
  await item(page, '1.0').getByRole('button', { name: 'Release' }).click()
  const move = dialog(page).getByLabel('Move unfinished issues to')
  await expect(move).toHaveAccessibleDescription(/with this fix version: 1\./)
  await expect(dialog(page).getByLabel('Release date')).toHaveValue(/^\d{4}-\d\d-\d\d$/)
  await move.selectOption({ label: '2.0' })
  await dialog(page).getByRole('button', { name: 'Release', exact: true }).click()
  await expect(dialog(page)).toBeHidden()
  await expect(names(page)).toHaveText(['2.0'])
  await expect(item(page, '2.0')).toContainText('To do: 1.')

  // Two versions become one.
  await main(page).getByLabel('Show versions').selectOption('All versions')
  await expect(item(page, '1.0')).toContainText('This version is released.')
  await item(page, '1.0').getByRole('button', { name: 'Delete' }).click()
  await expect(dialog(page)).toContainText('0 with this as a fix version, 1 with this as an affected version')
  await dialog(page).getByLabel('Give the issues another version').selectOption({ label: '2.0' })
  await dialog(page).getByRole('button', { name: 'Delete' }).click()
  await expect(dialog(page)).toBeHidden()
  await expect(names(page)).toHaveText(['2.0'])
  const { fields } = await (await page.request.get('/rest/api/3/issue/' + issue)).json()
  expect(fields.versions.map((v: { name: string }) => v.name)).toEqual(['2.0'])
  await item(page, '2.0').getByRole('link', { name: 'Issues: 1' }).click()
  await expect(main(page).getByRole('link', { name: issue }).first()).toBeVisible()
})

test('give an issue versions, and read them in the history', async ({ page }) => {
  const project = projectOf(await newIssue(page.request))
  await add(page.request, project, '1.0', { released: true })
  await add(page.request, project, '2.0')
  await add(page.request, project, '0.9', { archived: true })
  await open(page, `/board?project=${project}`)
  await page.getByRole('button', { name: 'Create issue' }).click()
  await dialog(page).getByLabel('Summary *').fill('A broken window')
  const affected = dialog(page).getByLabel('Affected versions', { exact: true })
  await expect(affected.getByRole('option')).toHaveCount(3)
  await affected.selectOption({ label: '1.0' })
  await dialog(page).getByLabel('Fix versions', { exact: true }).selectOption({ label: '2.0' })
  await dialog(page).getByRole('button', { name: 'Create', exact: true }).click()
  await expect(dialog(page)).toBeHidden()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('A broken window')
  await expect(page.getByRole('button', { name: 'Edit: Affected versions' }).locator('..')).toContainText('1.0')
  await expect(field(page).locator('..')).toContainText('2.0')
  await field(page).click()
  await page.getByRole('button', { name: 'Remove 2.0' }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(field(page).locator('..')).toContainText('None')
  await page.getByRole('button', { name: 'History' }).click()
  await expect(main(page).getByRole('listitem').filter({ hasText: 'Fix versions' })).toHaveCount(1)
})

test('a search by a function shows versions in a column', async ({ page }) => {
  const issue = await newIssue(page.request)
  const project = projectOf(issue)
  const [one, two] = [await add(page.request, project, '1.0', { released: true }), await add(page.request, project, '2.0', { released: true })]
  await have(page.request, issue, { fixVersions: [one, two] })
  const reply = await page.request.post('/rest/api/3/filter', { data: { name: 'Shipped with ' + issue, jql: `fixVersion = latestReleasedVersion(${project})` } })
  const { id } = await reply.json()
  expect((await page.request.put(`/rest/api/3/filter/${id}/columns`, { data: { columns: ['issuekey', 'fixVersions'] } })).status()).toBe(200)
  await open(page, `/search?filter=${id}`)
  await expect(main(page)).toContainText(issue)
  await expect(main(page)).toContainText(/1\.0,? *2\.0/)
})

test('members only read, and failures say so', async ({ page }) => {
  const server = createMockServer()
  const send = (method: string, path: string, body: object) => server(new Request('http://localhost' + path, { method, body: JSON.stringify(body) }))
  await send('POST', '/rest/api/3/version', { project: 'DEMO', name: '1.0' })
  await send('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
  await answerWith(page, server)
  await open(page, '/projects/DEMO/versions')
  await expect(item(page, '1.0')).toBeVisible()
  await expect(main(page).getByRole('button')).toHaveCount(0)

  await page.goto('/projects/NONE/versions')
  await expect(page.getByText(en['project.notFoundText'])).toBeVisible()

  await page.route('**/project/DEMO/version?*', (route) => route.fulfill({ status: 500 }))
  await page.goto('/projects/DEMO/versions')
  await expect(page.getByText(en['error.text'])).toBeVisible()
  await page.unroute('**/project/DEMO/version?*')
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(item(page, '1.0')).toBeVisible()
})

test('a change that fails says so beside the version', async ({ page }) => {
  const project = projectOf(await newIssue(page.request))
  await add(page.request, project, '1.0')
  await open(page, `/projects/${project}/versions`)
  await page.route('**/rest/api/3/version/*', (route) => route.fulfill({ status: 500 }))
  await item(page, '1.0').getByRole('button', { name: 'Archive' }).click()
  await expect(item(page, '1.0').getByRole('alert')).toHaveText(en['issue.saveFailed'])
})

for (const [locale, theme, text] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test('versions fit and are accessible in ' + locale, async ({ page }) => {
    const long = 'Donaudampfschifffahrtsgesellschaftskapitänsmütze'
    const issue = await newIssue(page.request)
    const project = projectOf(issue)
    const id = await add(page.request, project, long, { description: long, startDate: '2020-01-01', releaseDate: '2020-01-31' })
    await add(page.request, project, 'גרסת האביב')
    await have(page.request, issue, { fixVersions: [id] })
    await page.setViewportSize({ width: 320, height: 700 })
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, `/projects/${project}/versions?status=all`, locale, theme)
    await expect(item(page, long)).toBeVisible()
    await fits()
    for (const [button, label] of [['version.edit', 'project.name'], ['version.release', 'sprint.moveTo'], ['action.delete', 'version.replacement']] as const) {
      await item(page, long).getByRole('button', { name: text[button], exact: true }).click()
      await expect(dialog(page).getByLabel(text[label])).toBeVisible()
      await fits()
      await page.keyboard.press('Escape')
      await expect(dialog(page)).toBeHidden()
    }
    await page.goto(`/browse/${issue}`)
    await expect(main(page).getByText(long)).toBeVisible()
    await fits()
    await main(page).getByText(long).locator('xpath=ancestor::*[.//button][1]').getByRole('button').click()
    await expect(page.getByLabel(text['issue.fixVersions'], { exact: true })).toBeVisible()
    await fits()
  })
}
