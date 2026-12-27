import { expect, test, type Page } from '@playwright/test'
import { checkPage, choose, newIssue, open } from './helpers'

const types = '/rest/api/3/issuetype'
const schemes = '/rest/api/3/issuetypescheme'
// All specs share the lists, so each test adds entries of its own.
const unique = (word: string) => word + ' ' + crypto.randomUUID().slice(0, 8)
async function addType(page: Page, name: string) {
  const reply = await page.request.post(types, { data: { name } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).id as string
}
async function addScheme(page: Page, name: string, issueTypeIds: string[]) {
  const reply = await page.request.post(schemes, { data: { name, issueTypeIds } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).issueTypeSchemeId as string
}
async function assign(page: Page, key: string, issueTypeSchemeId: string) {
  const { id } = await (await page.request.get('/rest/api/3/project/' + key)).json()
  return page.request.put(schemes + '/project', { data: { projectId: id, issueTypeSchemeId } })
}
const main = (page: Page) => page.getByRole('main')
/** The entry of a type in the list of all types, which comes first. */
const entry = (page: Page, name: string) => main(page).getByRole('list').first().getByRole('listitem').filter({ hasText: name })
const scheme = (page: Page, name: string) => main(page).getByRole('region', { name, exact: true })

test('add, edit and delete an issue type', async ({ page }) => {
  await open(page, '/account')
  await main(page).getByRole('link', { name: 'Issue types' }).click()
  const dialog = page.getByRole('dialog')
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  const name = unique('Incident')
  await main(page).getByRole('button', { name: 'Add issue type' }).click()
  await dialog.getByLabel('Name *').fill('TASK')
  await save.click()
  await expect(dialog.getByLabel('Name *')).toHaveAttribute('aria-invalid', 'true')
  await dialog.getByLabel('Name *').fill(name)
  await dialog.getByLabel('Description').fill('Something needs quick help.')
  await dialog.getByRole('radio', { name: 'Flag' }).check()
  await save.click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, name)).toContainText('Something needs quick help.')

  const renamed = unique('Outage')
  await entry(page, name).getByRole('button', { name: 'Edit issue type' }).click()
  await expect(dialog.getByRole('radio', { name: 'Flag' })).toBeChecked()
  await dialog.getByLabel('Name *').fill(renamed)
  await save.click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, name)).toHaveCount(0)

  await entry(page, renamed).getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByText('Nothing uses this type.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, renamed)).toHaveCount(0)
})

test('a type gets its level when it is added', async ({ page }) => {
  await open(page, '/issue-types')
  const dialog = page.getByRole('dialog')
  const name = unique('Step')
  await main(page).getByRole('button', { name: 'Add issue type' }).click()
  await dialog.getByLabel('Name *').fill(name)
  await dialog.getByLabel('Level *').selectOption({ label: 'Sub-task: always belongs to another issue' })
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, name)).toContainText('Sub-task: always belongs')
  await entry(page, name).getByRole('button', { name: 'Edit issue type' }).click()
  await expect(dialog.getByLabel('Name *')).toHaveValue(name)
  await expect(dialog.getByLabel('Level *')).toHaveCount(0)
  await page.keyboard.press('Escape')

  // A scheme needs a type for other issues than sub-tasks.
  await main(page).getByRole('button', { name: 'Add scheme' }).click()
  await dialog.getByLabel('Name *').fill(unique('Steps'))
  await dialog.getByRole('checkbox', { name }).check()
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog.getByText('Choose at least one type')).toBeVisible()
})

test('does not add a type twice when only its icon failed', async ({ page }) => {
  await open(page, '/issue-types')
  const dialog = page.getByRole('dialog')
  const name = unique('Once')
  await main(page).getByRole('button', { name: 'Add issue type' }).click()
  await dialog.getByLabel('Name *').fill(name)
  await dialog.getByRole('radio', { name: 'Star' }).check()
  await page.route('**' + types + '/*', route => route.abort(), { times: 1 })
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  await expect(dialog.getByRole('alert').filter({ hasText: /\S/ })).toBeVisible()
  await save.click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, name)).toHaveCount(1)
})

test('a deleted type gives its issues another one that their project offers', async ({ page }) => {
  const [old, next, other] = [unique('Old'), unique('Next'), unique('Other')]
  const ids = [await addType(page, old), await addType(page, next)]
  await addType(page, other)
  const issue = await newIssue(page.request)
  const all = await addScheme(page, unique('All'), ['2', ...ids])
  expect((await assign(page, issue.split('-')[0]!, all)).status()).toBe(204)
  expect((await page.request.put('/rest/api/3/issue/' + issue, { data: { fields: { issuetype: { id: ids[0] } } } })).status()).toBe(204)

  await open(page, '/issue-types')
  await entry(page, old).getByRole('button', { name: 'Delete' }).click()
  const dialog = page.getByRole('dialog')
  const choice = dialog.getByLabel('New issue type *')
  await expect(choice).toBeVisible()
  await expect(choice.getByRole('option', { name: other })).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(choice).toHaveAttribute('aria-invalid', 'true')
  await choice.selectOption({ label: next })
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog).toBeHidden()
  await page.goto('/browse/' + issue)
  await expect(main(page).getByText(next).first()).toBeVisible()
})

test('a scheme decides what a project offers, in which order and with which default', async ({ page }) => {
  const [type, name] = [unique('Request'), unique('Support')]
  await addType(page, type)
  const issue = await newIssue(page.request) // a bug
  const key = issue.split('-')[0]!
  await open(page, '/issue-types')
  const dialog = page.getByRole('dialog')
  await main(page).getByRole('button', { name: 'Add scheme' }).click()
  await dialog.getByLabel('Name *').fill(name)
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog.getByText('Choose at least one type')).toBeVisible()
  await dialog.getByRole('checkbox', { name: 'Task', exact: true }).check()
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog).toBeHidden()

  const mine = scheme(page, name)
  const order = () => mine.getByRole('list').last().getByRole('listitem').allTextContents()
  await mine.getByRole('button', { name: 'Add to scheme' }).click()
  await dialog.getByLabel('Type', { exact: true }).selectOption({ label: type })
  await dialog.getByRole('button', { name: 'Add to scheme' }).click()
  await expect(dialog).toBeHidden()
  await expect.poll(async () => (await order()).length).toBe(2)
  const added = mine.getByRole('listitem').filter({ hasText: type })
  await added.getByRole('button', { name: 'Make default' }).click()
  await expect(added).toContainText('· Default')
  await added.getByRole('button', { name: 'Move up' }).press('Enter')
  await expect.poll(async () => (await order())[0]).toContain(type)

  // The project still has a bug, which this scheme doesn't offer.
  await page.goto('/projects/' + key)
  await main(page).getByRole('button', { name: 'Change issue types' }).click()
  await choose(dialog.getByLabel('Issue type scheme'), name)
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog.getByText('no longer offer: 1')).toBeVisible()
  await expect(dialog.getByRole('link', { name: 'Show issues' })).toBeVisible()
  expect((await page.request.put('/rest/api/3/issue/' + issue, { data: { fields: { issuetype: { name: 'Task' } } } })).status()).toBe(204)
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(main(page).getByRole('listitem').filter({ hasText: type })).toBeVisible()

  await page.goto('/board?project=' + key)
  await page.getByRole('button', { name: 'Create issue' }).click()
  await expect(dialog.getByLabel('Type').getByRole('option')).toHaveText([type, 'Task'])
  await expect(dialog.getByLabel('Type').locator('option:checked')).toHaveText(type)
})

test('says how many issues keep a type in a scheme', async ({ page }) => {
  const name = unique('Busy')
  const id = await addScheme(page, name, ['1', '2'])
  const issue = await newIssue(page.request)
  expect((await assign(page, issue.split('-')[0]!, id)).status()).toBe(204)
  await open(page, '/issue-types')
  const mine = scheme(page, name)
  await mine.getByRole('listitem').filter({ hasText: 'Bug' }).getByRole('button', { name: 'Remove from scheme' }).click()
  await expect(mine.getByText('no longer offer: 1')).toBeVisible()
  await mine.getByRole('link', { name: 'Show issues' }).click()
  await expect(main(page).getByRole('link', { name: new RegExp(issue) })).toBeVisible()
})

for (const [locale, theme, addName, edit] of [
  ['en', 'dark', 'Add issue type', 'Edit issue type'], ['de', 'light', 'Vorgangstyp hinzufügen', 'Vorgangstyp bearbeiten'], ['he', 'light', 'הוספת סוג משימה', 'עריכת סוג המשימה'],
] as const) {
  test('issue types fit and are accessible in ' + locale, async ({ page }) => {
    const name = unique('Wide')
    const id = await addType(page, name)
    await addScheme(page, unique('Narrow'), ['1', id])
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/issue-types', locale, theme)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await expect(entry(page, name)).toBeVisible()
    await fits()
    const dialog = page.getByRole('dialog')
    await entry(page, name).getByRole('button', { name: edit }).click()
    await expect(dialog.getByRole('radio').first()).toBeVisible()
    await fits()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await main(page).getByRole('button', { name: addName }).click()
    await expect(dialog.getByRole('textbox').first()).toBeVisible()
    await fits()
  })
}
