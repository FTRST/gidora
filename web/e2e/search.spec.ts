import { expect, test } from '@playwright/test'
import { checkDialog, checkPage, choose, newIssue, open } from './helpers'

test('controls, sorting, reload and Back keep the query', async ({ page, isMobile }) => {
  const key = await newIssue(page.request)
  const project = key.split('-')[0]!
  await open(page, '/search')
  if (isMobile) await page.getByRole('button', { name: 'Filters (0)', exact: true }).click()
  await choose(page.getByLabel('Project', { exact: true }), project, { value: project })
  await expect(page.getByRole('link', { name: new RegExp(key) })).toBeVisible()
  await choose(page.getByLabel('Assignee', { exact: true }), 'Nobody', { value: 'empty' })
  await expect(page.getByText('Showing 1 of 1')).toBeVisible()
  await page.getByLabel('Words').pressSequentially('unmatched')
  await page.getByLabel('Words').press('Enter')
  await expect(page.getByText('No matching issues')).toBeVisible()
  await page.goBack()
  await expect(page.getByRole('link', { name: new RegExp(key) })).toBeVisible()
  if (!isMobile) {
    await page.getByRole('button', { name: 'Updated' }).click()
    await expect.poll(() => new URL(page.url()).searchParams.get('jql')).toContain('ORDER BY updated ASC')
  }
  await page.reload()
  await page.getByRole('button', { name: 'JQL query' }).click()
  await expect(page.getByRole('combobox', { name: 'JQL query' })).toHaveValue(new RegExp(`project = "${project}" AND assignee IS EMPTY`))
  await page.getByRole('link', { name: new RegExp(key) }).click()
  await expect(page).toHaveURL(new RegExp('/browse/' + key + '$'))
})

test('complex queries stay intact and syntax errors have a position', async ({ page }) => {
  const jql = 'type = Bug OR NOT status = Done'
  await open(page, '/search?jql=' + encodeURIComponent(jql))
  await expect(page.getByText(/conditions that the simple controls/)).toBeVisible()
  const box = page.getByRole('combobox', { name: 'JQL query' })
  await expect(box).toHaveValue(jql)
  await box.fill('project =')
  await box.press('Enter')
  await expect(page.getByText(/line 1, column/)).toBeVisible()
  await page.getByRole('button', { name: 'Clear search' }).click()
  await expect(page.getByText(/Showing \d+ of/)).toBeVisible()
})

test('more results get focus and a bad token restarts the list', async ({ page }) => {
  await page.route('**/rest/api/3/search/jql', (route) => {
    const token = route.request().postDataJSON().nextPageToken
    if (token === 'gone') return route.fulfill({ status: 400, json: {} })
    const id = token ? '2' : '1'
    return route.fulfill({ json: { issues: [{ id, key: 'DEMO-' + id, fields: { summary: 'Sample' } }], nextPageToken: token ? 'gone' : 'next' } })
  })
  await open(page, '/search')
  const more = page.getByRole('button', { name: 'Show more' })
  await more.click()
  await expect(page.getByRole('link', { name: /DEMO-2/ })).toBeFocused()
  await more.click()
  await expect(page.getByText(/search started again/)).toBeVisible()
  await expect(page.getByRole('link', { name: /DEMO-1/ })).toBeFocused()
  await expect(page.getByText('DEMO-2')).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`search in ${locale}, ${theme} fits and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = await newIssue(page.request, { summary: 'x'.repeat(255) })
    await open(page, '/search?jql=project%3D' + key.split('-')[0], locale, theme)
    await expect(page.getByRole('link', { name: new RegExp(key) })).toBeVisible()
    if (isMobile) await page.locator('main button[aria-expanded]').last().click()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
    await checkDialog(page, 'new filter')
  })
}
