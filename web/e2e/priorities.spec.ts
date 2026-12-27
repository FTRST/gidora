import { expect, test, type Page } from '@playwright/test'
import en from '../src/locales/en.json' with { type: 'json' }
import de from '../src/locales/de.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { checkPage, choose, newIssue, open } from './helpers'

const path = '/rest/api/3/priority'
const schemes = '/rest/api/3/priorityscheme'
// All specs share the priorities, so each test adds entries of its own.
const unique = (word: string) => word + ' ' + crypto.randomUUID().slice(0, 8)
async function addPriority(page: Page, name: string, statusColor = '#667085', avatarId = 1) {
  const reply = await page.request.post(path, { data: { name, statusColor, avatarId } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).id as string
}
async function addScheme(page: Page, name: string, priorityIds: number[], defaultPriorityId: number, projectIds: number[] = []) {
  const reply = await page.request.post(schemes, { data: { name, priorityIds, defaultPriorityId, projectIds } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).id as string
}
async function projectId(page: Page, key: string) {
  const { id } = await (await page.request.get('/rest/api/3/project/' + key)).json()
  return Number(id)
}
async function forgetProject(page: Page, schemeId: string, id: number) {
  const reply = await page.request.put(schemes + '/' + schemeId, { data: { projects: { remove: { ids: [id] } } } })
  expect(reply.ok(), await reply.text()).toBe(true)
}
async function removeScheme(page: Page, id: string) {
  const reply = await page.request.delete(schemes + '/' + id)
  expect(reply.ok(), await reply.text()).toBe(true)
}
async function removePriority(page: Page, id: string) {
  const reply = await page.request.delete(path + '/' + id)
  expect(reply.status(), await reply.text()).toBe(303)
}
const main = (page: Page) => page.getByRole('main')
const entry = (page: Page, name: string) => main(page).getByRole('list').first().getByRole('listitem').filter({ hasText: name })
const scheme = (page: Page, name: string) => main(page).getByRole('region', { name, exact: true })
const chip = (scope: ReturnType<Page['getByRole']>, name: string) => scope.locator('[style*="background-color"]').filter({ hasText: name }).first()

test('add, edit, recolour and delete a priority', async ({ page }) => {
  await open(page, '/account')
  await main(page).getByRole('link', { name: 'Priorities' }).click()
  const dialog = page.getByRole('dialog')
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  const name = unique('Incident')
  await main(page).getByRole('button', { name: 'Add priority' }).click()
  await dialog.getByLabel('Name *').fill('HIGHEST')
  await save.click()
  await expect(dialog.getByLabel('Name *')).toHaveAttribute('aria-invalid', 'true')
  await dialog.getByLabel('Name *').fill(name)
  await dialog.getByLabel('Description').fill('Needs a quick answer.')
  await dialog.getByLabel('Colour *').fill('#zzzzzz')
  await save.click()
  await expect(dialog.getByLabel('Colour *')).toHaveAttribute('aria-invalid', 'true')
  await dialog.getByLabel('Colour *').fill('#b42318')
  await dialog.getByRole('radio', { name: 'Double chevron up' }).check()
  await save.click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, name)).toContainText('Needs a quick answer.')
  await expect(chip(entry(page, name), name)).toBeVisible()
  await expect(chip(entry(page, name), name)).toHaveCSS('background-color', 'rgb(180, 35, 24)')
  await expect(chip(entry(page, name), name)).toContainText(name)

  const renamed = unique('Outage')
  await entry(page, name).getByRole('button', { name: 'Edit priority' }).click()
  await expect(dialog.getByRole('radio', { name: 'Double chevron up' })).toBeChecked()
  await dialog.getByLabel('Name *').fill(renamed)
  await dialog.getByLabel('Colour *').fill('#175cd3')
  await dialog.getByRole('radio', { name: 'Diamond' }).check()
  await save.click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, name)).toHaveCount(0)
  await expect(entry(page, renamed)).toBeVisible()
  await expect(chip(entry(page, renamed), renamed)).toHaveCSS('background-color', 'rgb(23, 92, 211)')
  await expect(chip(entry(page, renamed), renamed)).toContainText(renamed)

  await entry(page, renamed).getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByText('Nothing uses this priority.')).toBeVisible()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, renamed)).toHaveCount(0)
})

test('reorder priorities and choose the default', async ({ page }) => {
  const [first, second] = [unique('First'), unique('Second')]
  const [firstId, secondId] = [await addPriority(page, first), await addPriority(page, second)]
  for (const id of [firstId, secondId]) {
    expect((await page.request.put(path + '/move', { data: { ids: [id], position: 'First' } })).status()).toBe(204)
  }
  await open(page, '/priorities')
  const order = async () => (await main(page).getByRole('list').first().getByRole('listitem').allTextContents())
    .flatMap(text => [first, second].filter(name => text.includes(name)))
  await expect.poll(order).toEqual([second, first])
  await entry(page, first).getByRole('button', { name: 'Move up' }).click()
  await expect.poll(order).toEqual([first, second])

  // The default is shared by all projects, so this request doesn't arrive.
  let sent: unknown
  await page.route('**' + path + '/default', route => {
    sent = route.request().postDataJSON()
    return route.fulfill({ status: 204 })
  })
  await entry(page, first).getByRole('button', { name: 'Make default' }).click()
  await expect.poll(() => sent).toEqual({ id: firstId })
  await page.unroute('**' + path + '/default')
  await removePriority(page, firstId)
  await removePriority(page, secondId)
})

test('deleting a priority gives its issues another one their project offers', async ({ page }) => {
  const name = unique('Urgent')
  const old = await addPriority(page, name)
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  const id = await projectId(page, key)
  const schemeId = await addScheme(page, unique('Support'), [Number(old), 3], 3, [id])
  expect((await page.request.put('/rest/api/3/issue/' + issue, { data: { fields: { priority: { id: old } } } })).status()).toBe(204)
  await open(page, '/priorities')
  const dialog = page.getByRole('dialog')
  await expect(entry(page, name)).toContainText('Issues: 1')
  await entry(page, name).getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog.getByLabel('New priority *')).toHaveAttribute('aria-invalid', 'true')
  await dialog.getByLabel('New priority *').selectOption({ label: 'Medium' })
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, name)).toHaveCount(0)

  await page.goto('/browse/' + issue)
  await expect(chip(main(page).getByRole('article'), 'Medium')).toBeVisible()
  await expect(chip(main(page).getByRole('article'), 'Medium')).toContainText('Medium')
  await forgetProject(page, schemeId, id)
  await removeScheme(page, schemeId)
})

test('a priority scheme chooses priorities, order, default and projects', async ({ page }) => {
  const name = unique('Support')
  const renamed = unique('Requests')
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  await open(page, '/account')
  await main(page).getByRole('link', { name: 'Priority schemes' }).click()
  const dialog = page.getByRole('dialog')
  const save = dialog.getByRole('button', { name: 'Save', exact: true })
  await main(page).getByRole('button', { name: 'Add scheme' }).click()
  await dialog.getByLabel('Name *').fill(name)
  await save.click()
  await expect(dialog.getByText('Choose at least one priority.')).toBeVisible()
  await dialog.getByRole('checkbox', { name: 'Highest', exact: true }).check()
  await dialog.getByRole('checkbox', { name: 'Medium', exact: true }).check()
  await save.click()
  await expect(dialog).toBeHidden()

  let mine = scheme(page, name)
  const order = () => mine.getByRole('list').last().getByRole('listitem').allTextContents()
  await mine.getByRole('button', { name: 'Add to scheme' }).click()
  await dialog.getByRole('button', { name: 'Add to scheme' }).click()
  await expect(dialog.getByLabel('Priority', { exact: true })).toBeFocused()
  await expect(dialog.getByLabel('Priority', { exact: true })).toHaveAttribute('aria-invalid', 'true')
  await dialog.getByLabel('Priority', { exact: true }).selectOption({ label: 'High' })
  await dialog.getByRole('button', { name: 'Add to scheme' }).click()
  await expect(dialog).toBeHidden()
  await expect.poll(async () => (await order()).length).toBe(3)
  const added = mine.getByRole('listitem').filter({ hasText: 'High' }).filter({ hasNotText: 'Highest' })
  await added.getByRole('button', { name: 'Make default' }).click()
  await expect(added).toContainText('Default priority')

  // Moving changes the order everywhere, so this request doesn't arrive.
  let moved: unknown
  await page.route('**' + path + '/move', route => {
    moved = route.request().postDataJSON()
    return route.fulfill({ status: 204 })
  })
  await added.getByRole('button', { name: 'Move up' }).click()
  await expect.poll(() => moved).toEqual({ ids: ['2'], position: 'First' })
  await page.unroute('**' + path + '/move')

  await mine.getByRole('button', { name: 'Edit name and description' }).click()
  await dialog.getByLabel('Name *').fill(renamed)
  await dialog.getByLabel('Description').fill('For requests from the shop.')
  await save.click()
  await expect(dialog).toBeHidden()
  await expect(scheme(page, name)).toHaveCount(0)
  mine = scheme(page, renamed)
  await expect(mine).toContainText('For requests from the shop.')

  await mine.getByRole('button', { name: 'Add project' }).click()
  await choose(dialog.getByLabel('Project', { exact: true }), `${key} Demo shop`)
  await dialog.getByRole('button', { name: 'Add project' }).click()
  await expect(dialog).toBeHidden()
  await expect(mine.getByRole('link', { name: 'Demo shop' })).toBeVisible()
  await mine.getByRole('button', { name: 'Remove project' }).click()
  await expect(mine.getByRole('link', { name: 'Demo shop' })).toHaveCount(0)

  await mine.getByRole('button', { name: 'Delete scheme' }).click()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(scheme(page, renamed)).toHaveCount(0)
})

test('says how many issues keep a priority in a scheme', async ({ page }) => {
  const name = unique('Busy')
  const urgentName = unique('Urgent')
  const urgent = await addPriority(page, urgentName)
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  const id = await projectId(page, key)
  const schemeId = await addScheme(page, name, [Number(urgent), 3], 3, [id])
  expect((await page.request.put('/rest/api/3/issue/' + issue, { data: { fields: { priority: { id: urgent } } } })).status()).toBe(204)
  await open(page, '/priority-schemes')
  const mine = scheme(page, name)
  await mine.getByRole('listitem').filter({ hasText: urgentName }).getByRole('button', { name: 'Remove from scheme' }).click()
  await expect(mine.getByText('would no longer offer: 1')).toBeVisible()
  await mine.getByRole('link', { name: 'Show issues' }).click()
  await expect(main(page).getByRole('link', { name: new RegExp(issue) })).toBeVisible()

  expect((await page.request.put('/rest/api/3/issue/' + issue, { data: { fields: { priority: { id: '3' } } } })).status()).toBe(204)
  await forgetProject(page, schemeId, id)
  await removeScheme(page, schemeId)
  await removePriority(page, urgent)
})

test('names the deleted projects that still use a priority or a scheme', async ({ page }) => {
  const priority = unique('Kept')
  const priorityId = await addPriority(page, priority)
  const name = unique('Kept scheme')
  const schemeId = await addScheme(page, name, [3], 3)
  await open(page, '/priorities')
  const dialog = page.getByRole('dialog')
  await page.route('**' + path + '/*', route => route.request().method() === 'DELETE'
    ? route.fulfill({ status: 409, json: { errors: { trash: 'OLD' } } }) : route.continue())
  await entry(page, priority).getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'OLD' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await page.unroute('**' + path + '/*')
  await removePriority(page, priorityId)

  await page.goto('/priority-schemes')
  await page.route('**' + schemes + '/*', route => route.request().method() === 'DELETE'
    ? route.fulfill({ status: 409, json: { errors: { trash: 'OLD' } } }) : route.continue())
  const mine = scheme(page, name)
  await mine.getByRole('button', { name: 'Delete scheme' }).click()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'OLD' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await page.unroute('**' + schemes + '/*')
  await removeScheme(page, schemeId)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`priorities, schemes, issue and board fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    const t = { en, de, he }[locale] as typeof en
    const name = unique('Wide')
    const priorityId = await addPriority(page, name, '#667085', 3)
    const schemeName = unique('Narrow')
    const schemeId = await addScheme(page, schemeName, [1, 3, Number(priorityId)], 3)
    const issue = await newIssue(page.request)
    const key = issue.split('-')[0]!
    await page.setViewportSize({ width: 320, height: 700 })
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    const dialog = page.getByRole('dialog')

    await open(page, '/priorities', locale, theme)
    await expect(entry(page, name)).toBeVisible()
    await expect(chip(entry(page, name), name)).toBeVisible()
    await expect(chip(entry(page, name), name)).toContainText(name)
    await fits()
    await entry(page, name).getByRole('button', { name: t['priorities.edit'] }).click()
    await expect(dialog.getByRole('radio').first()).toBeVisible()
    await fits()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await main(page).getByRole('button', { name: t['priorities.add'] }).click()
    await expect(dialog.getByRole('textbox').first()).toBeVisible()
    await fits()
    await page.keyboard.press('Escape')

    await open(page, '/priority-schemes', locale, theme)
    const mine = scheme(page, schemeName)
    await expect(mine).toBeVisible()
    await expect(chip(mine, t['name.medium'])).toBeVisible()
    await expect(chip(mine, t['name.medium'])).toContainText(t['name.medium'])
    await expect(chip(mine, t['name.highest'])).toContainText(t['name.highest'])
    await fits()
    await mine.getByRole('button', { name: t['schemes.edit'] }).click()
    await expect(dialog.getByRole('textbox').first()).toBeVisible()
    await fits()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await main(page).getByRole('button', { name: t['schemes.add'], exact: true }).click()
    await expect(dialog.getByRole('textbox').first()).toBeVisible()
    await fits()
    await page.keyboard.press('Escape')

    await open(page, '/browse/' + issue, locale, theme)
    await expect(chip(main(page).getByRole('article'), t['name.medium'])).toBeVisible()
    await expect(chip(main(page).getByRole('article'), t['name.medium'])).toContainText(t['name.medium'])
    await fits()

    await open(page, '/board?project=' + key, locale, theme)
    const card = page.getByRole('link', { name: new RegExp(issue) })
    await expect(card).toBeVisible()
    await expect(card).toContainText(t['name.medium'])
    await expect(chip(card, t['name.medium'])).toContainText(t['name.medium'])
    await fits()

    await removePriority(page, priorityId)
    await removeScheme(page, schemeId)
  })
}
