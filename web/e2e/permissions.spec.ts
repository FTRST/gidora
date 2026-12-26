import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

test('retries a permission lookup and checks actions separately even for a server administrator', async ({ page }) => {
  const key = await newIssue(page.request)
  let calls = 0
  await page.route('**/rest/api/3/mypermissions*', (route) => {
    if (++calls === 1) return route.abort()
    return route.fulfill({ json: { permissions: { ASSIGN_ISSUES: { havePermission: true } } } })
  })
  await open(page, `/browse/${key}`)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByRole('button', { name: 'Edit: Assignee' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Edit: Summary' })).toHaveCount(0)
  await expect(page.locator('[data-add]')).toHaveCount(0)
  expect(calls).toBe(2)
})

test('the board checks permissions once for all cards', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  const fields = { project: { key }, issuetype: { name: 'Task' }, summary: 'Second card' }
  expect((await page.request.post('/rest/api/3/issue', { data: { fields } })).status()).toBe(201)
  const lookups: (string | null)[] = []
  page.on('request', request => {
    const url = new URL(request.url())
    if (url.pathname === '/rest/api/3/mypermissions') lookups.push(url.searchParams.get('projectKey'))
  })
  await open(page, `/board?project=${key}`)
  await expect(page.getByRole('button', { name: new RegExp(`^Move ${key}-`) })).toHaveCount(2)
  expect(lookups).toEqual([key])
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`read-only issue fits and passes accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    const key = await newIssue(page.request)
    await page.route('**/rest/api/3/mypermissions*', (route) => route.fulfill({ json: { permissions: { BROWSE_PROJECTS: { havePermission: true } } } }))
    const loaded = page.waitForResponse('**/rest/api/3/mypermissions*')
    await open(page, `/browse/${key}`, locale, theme)
    await loaded
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('It breaks')
    await expect(page.locator('[data-edit], [data-add]')).toHaveCount(0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
