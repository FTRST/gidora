import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const columnsOf = (page: Page) => new URL(page.url()).searchParams.get('columns')
/** The names over the table's columns, or beside the values on a phone. */
const names = (page: Page) => page.locator('main th:visible, main dt:visible')
const search = (key: string) => '/search?jql=' + encodeURIComponent('key = ' + key)

test('choose and order columns by keyboard, and keep them in the address', async ({ page, isMobile }) => {
  const key = await newIssue(page.request, { duedate: '2027-01-31', labels: ['shop'] })
  await open(page, search(key))
  await expect(names(page).filter({ hasText: 'Priority' })).toBeVisible()
  const dialog = page.getByRole('dialog')
  await button(page, 'Columns').press('Enter')
  await expect(dialog.getByRole('checkbox', { name: 'Key', exact: true })).toBeDisabled()
  await expect(dialog.getByRole('checkbox', { name: 'Summary', exact: true })).toBeChecked()
  for (const name of ['Type', 'Status', 'Priority', 'Assignee', 'Updated', 'Due date', 'Labels']) {
    await dialog.getByRole('checkbox', { name, exact: true }).press('Space')
  }
  const rows = dialog.getByRole('listitem')
  await expect(rows).toHaveCount(4)
  const labels = rows.filter({ hasText: 'Labels' })
  await labels.getByRole('button', { name: 'Move up' }).press('Enter')
  await expect(labels.getByRole('button', { name: 'Move up' })).toBeFocused()
  await expect(rows.nth(2)).toContainText('Labels')
  await rows.nth(2).getByRole('button', { name: 'Move down' }).press('Enter')
  // The last row can't go further down.
  await expect(rows.nth(3).getByRole('button', { name: 'Move up' })).toBeFocused()
  await rows.nth(3).getByRole('button', { name: 'Move up' }).press('Enter')

  const request = page.waitForRequest('**/rest/api/3/search/jql')
  await button(page, 'Apply').press('Enter')
  expect((await request).postDataJSON().fields.sort()).toEqual(['duedate', 'labels', 'security', 'summary'])
  await expect(dialog).toBeHidden()
  await expect(button(page, 'Columns')).toBeFocused()
  await expect.poll(() => columnsOf(page)).toBe('issuekey,summary,labels,duedate')
  const shown = isMobile ? ['Labels', 'Due date'] : ['Key', 'Summary', 'Labels', 'Due date']
  const check = async () => {
    await expect(names(page)).toHaveText(shown)
    await expect(page.getByText('Jan 31, 2027').filter({ visible: true })).toBeVisible()
  }
  await check()
  await page.reload()
  await check()

  // A new search starts with the last choice. The default forgets it.
  await open(page, '/search')
  await expect(names(page).filter({ hasText: 'Labels' }).first()).toBeVisible()
  await button(page, 'Columns').click()
  await button(page, 'Use default columns').click()
  await button(page, 'Apply').click()
  await expect(dialog).toBeHidden()
  await expect(names(page).filter({ hasText: 'Priority' }).first()).toBeVisible()
  await expect(names(page).filter({ hasText: 'Labels' })).toHaveCount(0)
  expect(columnsOf(page)).toBeNull()
})

test('a link skips unknown and repeated fields, and a new query keeps the columns', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, search(key) + '&columns=status,nothing,status,customfield_999999')
  await expect(names(page).filter({ hasText: 'Status' })).toHaveCount(1)
  await expect(names(page).filter({ hasText: 'Priority' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: new RegExp(key) }).filter({ visible: true }).first()).toBeVisible()
  // The simple search can't show a key, so the query is open already.
  const box = page.getByRole('combobox', { name: 'JQL query' })
  await box.fill('project = ' + key.split('-')[0])
  // Changing the columns keeps a query that is not finished.
  await button(page, 'Columns').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('checkbox', { name: 'Reporter', exact: true }).check()
  await button(page, 'Apply').click()
  await expect(dialog).toBeHidden()
  await expect.poll(() => columnsOf(page)).toBe('issuekey,summary,status,reporter')
  await expect(box).toHaveValue('project = ' + key.split('-')[0])
  await box.press('Enter')
  await expect.poll(() => new URL(page.url()).searchParams.get('jql')).toBe('project = ' + key.split('-')[0])
  expect(columnsOf(page)).toBe('issuekey,summary,status,reporter')
  await expect(names(page).filter({ hasText: 'Reporter' })).toBeVisible()
})

test('too many columns are refused with a reason', async ({ page }) => {
  await open(page, '/search')
  await button(page, 'Columns').click()
  const dialog = page.getByRole('dialog')
  for (const name of ['Project', 'Reporter', 'Created', 'Due date', 'Labels', 'Resolution']) {
    await dialog.getByRole('checkbox', { name, exact: true }).check()
  }
  const message = dialog.getByText(/at most 10 columns.*You have chosen 11/)
  await expect(message).toBeVisible()
  await button(page, 'Apply').click()
  await expect(dialog).toBeVisible()
  await dialog.getByRole('checkbox', { name: 'Resolution', exact: true }).uncheck()
  await expect(message).toBeHidden()
  await button(page, 'Apply').click()
  await expect(dialog).toBeHidden()
  await expect.poll(() => columnsOf(page)?.split(',').length).toBe(12)
})

test('a filter keeps its columns, and says when they were not saved', async ({ page }) => {
  const key = await newIssue(page.request)
  const reply = await page.request.post('/rest/api/3/filter', { data: { name: key, jql: 'key = ' + key } })
  const id = (await reply.json()).id
  const saved = async (filter: string) => (await (await page.request.get(`/rest/api/3/filter/${filter}/columns`)).json()).map((c: { value: string }) => c.value)
  await open(page, '/search?filter=' + id)
  await expect(names(page).filter({ hasText: 'Priority' })).toBeVisible()
  await expect(button(page, 'Update filter')).toHaveCount(0)
  const dialog = page.getByRole('dialog')
  await button(page, 'Columns').click()
  await expect(dialog.getByText(/choose “Update filter” afterwards/)).toBeVisible()
  await dialog.getByRole('checkbox', { name: 'Priority', exact: true }).uncheck()
  await button(page, 'Apply').click()
  await expect(dialog).toBeHidden()

  await page.route('**/filter/*/columns', (route) => route.request().method() === 'PUT' ? route.fulfill({ status: 500, json: {} }) : route.fallback())
  await button(page, 'Update filter').click()
  const warning = page.getByRole('alert').filter({ hasText: 'its columns weren’t' })
  await expect(warning).toBeVisible()
  await expect(button(page, 'Update filter')).toBeVisible()
  await page.unroute('**/filter/*/columns')
  await button(page, 'Update filter').click()
  await expect(page).toHaveURL(new RegExp(`/search\\?filter=${id}$`))
  await expect(button(page, 'Update filter')).toHaveCount(0)
  await expect(warning).toHaveCount(0)
  const expected = ['issuetype', 'issuekey', 'summary', 'status', 'assignee', 'updated']
  expect(await saved(id)).toEqual(expected)
  // The filter's own columns, not the last choice in this browser.
  await page.evaluate(() => localStorage.removeItem('gidora.columns'))
  await page.reload()
  await expect(names(page).filter({ hasText: 'Status' })).toBeVisible()
  await expect(names(page).filter({ hasText: 'Priority' })).toHaveCount(0)

  // A copy takes the columns along.
  await page.goto(`/search?filter=${id}&columns=issuekey,summary,labels`)
  await button(page, 'Save as new').click()
  await dialog.getByLabel('Filter name').fill(key + ' copy')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page).toHaveURL(/search\?filter=\d+$/)
  await expect(page.getByText(key + ' copy')).toBeVisible()
  await expect(names(page).filter({ hasText: 'Labels' })).toBeVisible()
  expect(await saved(new URL(page.url()).searchParams.get('filter')!)).toEqual(['issuekey', 'summary', 'labels'])
  expect(await saved(id)).toEqual(expected)
})

const twelve = 'issuekey,summary,project,issuetype,status,priority,assignee,reporter,created,duedate,labels,description'
for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`chosen columns in ${locale}, ${theme} fit and pass accessibility checks`, async ({ page, isMobile }) => {
    await page.setViewportSize(isMobile ? { width: 320, height: 640 } : { width: 1280, height: 800 })
    const key = await newIssue(page.request, { summary: 'x'.repeat(255), labels: ['y'.repeat(255)], duedate: '2027-01-31' })
    await open(page, search(key) + '&columns=' + twelve, locale, theme)
    // Too many for a table, so every width shows cards.
    await expect(names(page)).toHaveCount(10)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await fits()
    await page.locator('main button[aria-haspopup=dialog]').click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('listitem')).toHaveCount(12)
    // One more than allowed also shows the message.
    await dialog.getByRole('checkbox', { checked: false }).first().check()
    await expect(dialog.getByRole('alert')).not.toBeEmpty()
    expect(await dialog.evaluate((d) => Math.max(d.scrollWidth - d.clientWidth, ...[...d.querySelectorAll('div')]
      .filter((e) => getComputedStyle(e).overflowY === 'auto').map((e) => e.scrollWidth - e.clientWidth)))).toBeLessThanOrEqual(0)
    await fits()
  })
}
