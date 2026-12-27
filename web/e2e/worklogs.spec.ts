import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

test('log, correct and remove work', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key)
  const dialog = page.getByRole('dialog')
  await page.getByRole('button', { name: 'Log work', exact: true }).press('Enter')
  await dialog.getByLabel('Time spent', { exact: true }).fill('1h 30m')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await page.getByRole('button', { name: 'Edit work entry' }).click()
  await dialog.getByLabel('Time spent', { exact: true }).fill('20m')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await page.reload()
  await expect(page.getByText('20m', { exact: true }).first()).toBeVisible()
  await page.getByRole('button', { name: 'Delete work entry' }).click()
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('No work logged yet.')).toBeVisible()
})

for (const [locale, theme, name] of [['en', 'dark', 'Log work'], ['de', 'light', 'Arbeit erfassen'], ['he', 'light', 'דיווח עבודה']] as const) {
  test(`work fits and passes accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    const key = await newIssue(page.request)
    await open(page, '/browse/' + key, locale, theme)
    await page.getByRole('button', { name, exact: true }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}

test('an estimate and a work entry appear in search', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key)
  await page.getByRole('button', { name: 'Edit: Original estimate' }).click()
  await page.getByLabel('Original estimate', { exact: true }).fill('1d')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Edit: Remaining estimate' })).toContainText('1d')
  await page.getByRole('button', { name: 'Log work', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Time spent', { exact: true }).fill('30m')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Edit: Remaining estimate' })).toContainText('7h 30m')
  const query = `key = ${key} AND worklogAuthor = currentUser() ORDER BY timeSpent`
  await open(page, '/search?jql=' + encodeURIComponent(query) + '&columns=timeestimate,timespent')
  for (const value of ['7h 30m', '30m']) {
    await expect(page.locator('main td:visible, main dd:visible').filter({ hasText: new RegExp('^' + value + '$') })).toBeVisible()
  }
})
