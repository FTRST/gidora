import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const types = '/rest/api/3/issueLinkType'
// All specs share the list of types, so each test adds one of its own.
const unique = (word: string) => word + ' ' + crypto.randomUUID().slice(0, 8)
/** Adds a second issue to the project of the first and returns its key. */
async function another(page: Page, issue: string, summary: string) {
  const reply = await page.request.post('/rest/api/3/issue', { data: { fields: { project: { key: issue.split('-')[0] }, issuetype: { name: 'Story' }, summary } } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).key as string
}
async function link(page: Page, inward: string, outward: string, id = '1') {
  const reply = await page.request.post('/rest/api/3/issueLink', { data: { type: { id }, inwardIssue: { key: inward }, outwardIssue: { key: outward } } })
  expect(reply.status(), await reply.text()).toBe(201)
}
async function addType(page: Page, name: string, outward: string, inward: string) {
  const reply = await page.request.post(types, { data: { name, outward, inward } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).id as string
}
const links = (page: Page, name = 'Linked issues') => page.getByRole('region', { name, exact: true })
const main = (page: Page) => page.getByRole('main')

test('link two issues by title and by key, and remove a link', async ({ page }) => {
  const first = await newIssue(page.request)
  const title = unique('Order the parts')
  const second = await another(page, first, title)
  await open(page, `/browse/${first}?activity=history`)
  await links(page).getByRole('button', { name: 'Link an issue' }).click()
  const dialog = page.getByRole('dialog')
  const relation = dialog.getByLabel('This issue *')
  const issue = dialog.getByLabel('Issue *', { exact: true })
  await expect(relation).toBeFocused()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(relation).toHaveAttribute('aria-invalid', 'true')
  await expect(relation).toBeFocused()
  await relation.selectOption('is blocked by')
  await dialog.getByLabel('Find by key or summary').fill(title.slice(6))
  await expect(issue.locator('option')).toHaveText(['Choose an issue', `${second} ${title}`])
  await issue.selectOption(second)
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(links(page).getByRole('heading', { name: 'is blocked by' })).toBeVisible()
  await expect(links(page).getByRole('listitem')).toHaveText([new RegExp(`${second} ${title}.*Story.*To Do`)])
  await expect(page.locator('ol > li').last()).toContainText(`Link between issues`)
  await expect(page.locator('ol > li').last().locator('dd')).toContainText(second)

  // A key is enough, and what is found by it is chosen.
  await links(page).getByRole('button', { name: 'Link an issue' }).click()
  await relation.selectOption('relates to')
  await dialog.getByLabel('Find by key or summary').fill(second.toLowerCase())
  await expect(issue).toHaveValue(second)
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(links(page).getByRole('listitem')).toHaveCount(2)

  await links(page).getByRole('link', { name: second }).first().click()
  await expect(page).toHaveURL(new RegExp(`/browse/${second}`))
  await expect(links(page).getByRole('heading', { level: 3 })).toHaveText(['blocks', 'relates to', 'Web links'])
  await links(page).getByRole('button', { name: 'Remove link' }).first().click()
  await expect(dialog).toContainText(`blocks ${first} It breaks`)
  await dialog.getByRole('button', { name: 'Remove link' }).click()
  await expect(dialog).toBeHidden()
  await expect(links(page).getByRole('listitem')).toHaveCount(1)
  await expect(links(page).getByRole('heading', { level: 2 })).toBeFocused()
})

test('names the open issues that block this one until they are done', async ({ page }) => {
  const first = await newIssue(page.request)
  const second = await another(page, first, 'Comes first')
  const third = await another(page, first, 'Only related')
  await link(page, second, first)
  await link(page, third, first, '3')
  await link(page, first, third)
  await open(page, `/browse/${first}`)
  const blockers = page.getByRole('list', { name: 'Blocked by:' })
  await expect(blockers.getByRole('listitem')).toHaveText([second])
  expect((await page.request.post(`/rest/api/3/issue/${second}/transitions`, { data: { transition: { id: '3' } } })).status()).toBe(204)
  await page.reload()
  await expect(links(page).getByRole('listitem')).toHaveCount(3)
  await expect(blockers).toHaveCount(0)
})

test('says why a link can’t be added or removed', async ({ page }) => {
  const first = await newIssue(page.request)
  const second = await another(page, first, 'The other one')
  await link(page, second, first)
  await open(page, `/browse/${first}`)
  const dialog = page.getByRole('dialog')
  await page.route('**/rest/api/3/issueLink**', (route) => route.request().method() === 'GET' ? route.fallback()
    : route.fulfill({ status: route.request().method() === 'POST' ? 413 : 404, json: { errorMessages: ['No.'], errors: {} } }))
  await links(page).getByRole('button', { name: 'Remove link' }).click()
  await dialog.getByRole('button', { name: 'Remove link' }).click()
  await expect(dialog.getByRole('alert')).toContainText('could not be saved')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await links(page).getByRole('button', { name: 'Link an issue' }).click()
  await dialog.getByLabel('This issue *').selectOption('causes')
  await dialog.getByLabel('Find by key or summary').fill(second)
  await expect(dialog.getByLabel('Issue *', { exact: true })).toHaveValue(second)
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: '200 links' })).toBeVisible()
  // What was chosen isn't lost by accident.
  await page.keyboard.press('Escape')
  await dialog.getByRole('button', { name: 'Keep editing' }).click()
  await expect(dialog.getByLabel('This issue *')).toHaveValue('4 outward')
})

test('add, edit and delete a link type', async ({ page }) => {
  await open(page, '/account')
  await main(page).getByRole('link', { name: 'Link types' }).click()
  const entry = (name: string) => main(page).getByRole('listitem').filter({ hasText: name })
  const dialog = page.getByRole('dialog')
  const name = unique('Tests')
  await expect(entry('is blocked by')).toContainText('at the top of its page')
  await main(page).getByRole('button', { name: 'Add link type' }).click()
  await dialog.getByLabel('Name *').fill('BLOCKS')
  await dialog.getByLabel('Text on the first issue *').fill('tests')
  await dialog.getByLabel('Text on the second issue *').fill('is tested by')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByLabel('Name *')).toHaveAttribute('aria-invalid', 'true')
  await expect(dialog.getByLabel('Name *')).toBeFocused()
  await dialog.getByLabel('Name *').fill(name)
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(name)).toContainText('tests · is tested by')

  const first = await newIssue(page.request)
  const second = await another(page, first, 'Try it out')
  const { issueLinkTypes } = await (await page.request.get(types)).json()
  await link(page, second, first, issueLinkTypes.find((x: { name: string }) => x.name === name).id)
  const renamed = unique('Checks')
  await entry(name).getByRole('button', { name: 'Edit link type' }).click()
  await dialog.getByLabel('Name *').fill(renamed)
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(name)).toHaveCount(0)
  await expect(entry(renamed)).toContainText('Links: 1')
  await entry(renamed).getByRole('button', { name: 'Delete' }).click()
  await expect(dialog).toContainText('all links of this type: 1.')
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(renamed)).toHaveCount(0)
  await open(page, `/browse/${first}`)
  await expect(links(page)).toBeVisible()
  await expect(links(page).getByRole('listitem')).toHaveCount(0)
})

test('results have a column with the linked issues', async ({ page, isMobile }) => {
  const first = await newIssue(page.request)
  const second = await another(page, first, 'Found by its link')
  await link(page, first, second)
  await open(page, `/search?jql=${encodeURIComponent(`issue in linkedIssues(${first}, blocks)`)}&columns=issuekey,summary,issuelinks`)
  // A phone shows a list instead of the table.
  const row = main(page).getByRole(isMobile ? 'listitem' : 'row').filter({ hasText: 'Found by its link' })
  await expect(row).toContainText('Found by its link')
  await expect(row).toContainText(first)
})

for (const [locale, theme, section, add, remove, title, addType_] of [
  ['en', 'dark', 'Linked issues', 'Link an issue', 'Remove link', 'Link types', 'Add link type'],
  ['de', 'light', 'Verknüpfte Vorgänge', 'Vorgang verknüpfen', 'Verknüpfung entfernen', 'Verknüpfungsarten', 'Verknüpfungsart hinzufügen'],
  ['he', 'light', 'משימות מקושרות', 'קישור משימה', 'הסרת הקישור', 'סוגי קישורים', 'הוספת סוג קישור'],
] as const) {
  test('links fit and are accessible in ' + locale, async ({ page }) => {
    const long = 'Datenschutzgrundverordnungskonforme'.repeat(4)
    const first = await newIssue(page.request)
    const second = await another(page, first, long)
    const wide = 'x'.repeat(50) + crypto.randomUUID().slice(0, 8)
    await link(page, second, first)
    await link(page, second, first, await addType(page, wide, wide, 'עברית ' + wide.slice(6)))
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, `/browse/${first}?activity=history`, locale, theme)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await expect(links(page, section).getByRole('listitem')).toHaveCount(2)
    await expect(page.locator('ol > li')).toHaveCount(3)
    await fits()
    const dialog = page.getByRole('dialog')
    await links(page, section).getByRole('button', { name: remove }).first().click()
    await expect(dialog).toContainText(second)
    await fits()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await links(page, section).getByRole('button', { name: add }).click()
    await dialog.getByRole('searchbox').fill(second)
    await expect(dialog.getByRole('combobox').last()).toHaveValue(second)
    await fits()

    await open(page, '/link-types', locale, theme)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(title)
    await expect(main(page).getByRole('listitem').filter({ hasText: wide }).first()).toBeVisible()
    await fits()
    await main(page).getByRole('button', { name: addType_ }).click()
    await expect(dialog.getByRole('textbox')).toHaveCount(3)
    await fits()
  })
}
