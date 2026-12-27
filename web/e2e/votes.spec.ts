import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

test('vote, see who voted and withdraw', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}`)
  const people = page.getByRole('button', { name: 'Voters', exact: true })
  await people.click()
  await expect(page.getByRole('dialog')).toContainText('Nobody has voted yet.')
  await page.keyboard.press('Escape')
  await expect(people).toBeFocused()
  await page.getByRole('button', { name: 'Vote (0)' }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Vote added' })).toBeVisible()
  await page.reload()
  await people.click()
  await expect(page.getByRole('dialog')).toContainText('Ada Bello')
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Withdraw vote (1)' }).click()
  await expect(page.getByRole('button', { name: 'Vote (0)' })).toBeVisible()
})

for (const [locale, theme, name] of [['en', 'dark', 'Voters'], ['de', 'light', 'Abstimmende'], ['he', 'light', 'מצביעים']] as const) {
  test(`votes fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    const key = await newIssue(page.request)
    await open(page, `/browse/${key}`, locale, theme)
    await expect(page.getByRole('button', { name, exact: true })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await page.getByRole('button', { name, exact: true }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}

test('the Votes column shows the count for a voter search', async ({ page }) => {
  const key = await newIssue(page.request)
  expect((await page.request.post(`/rest/api/3/issue/${key}/votes`)).status()).toBe(204)
  const query = `key = ${key} AND voter = currentUser() ORDER BY votes DESC`
  await open(page, '/search?jql=' + encodeURIComponent(query) + '&columns=votes')
  await expect(page.locator('main th:visible, main dt:visible').filter({ hasText: 'Votes' })).toBeVisible()
  await expect(page.locator('main td:visible, main dd:visible').filter({ hasText: /^1$/ })).toBeVisible()
})
