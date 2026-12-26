import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

test('stop watching and start again', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}`)
  await page.getByRole('button', { name: 'Stop watching (1)' }).click()
  await expect(page.getByRole('button', { name: 'Watch (0)' })).toBeVisible()
  await page.getByRole('button', { name: 'Watchers', exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText('Nobody is watching this issue.')
  await page.keyboard.press('Escape')
  await page.reload()
  await page.getByRole('button', { name: 'Watch (0)' }).click()
  await expect(page.getByRole('button', { name: 'Stop watching (1)' })).toBeVisible()
})

test('automatic watching can be turned off', async ({ page }) => {
  // The other browser tests share this account.
  let enabled = true
  await page.route('**/rest/gidora/1/auto-watch', async (route) => {
    if (route.request().method() === 'PUT') {
      enabled = route.request().postDataJSON()
      return route.fulfill({ status: 204 })
    }
    await route.fulfill({ json: enabled })
  })
  await open(page, '/account')
  await page.getByRole('button', { name: 'Turn off automatic watching' }).click()
  await expect(page.getByRole('button', { name: 'Turn on automatic watching' })).toBeVisible()
  expect(enabled).toBe(false)
})

for (const [locale, theme, name] of [['en', 'dark', 'Watchers'], ['de', 'light', 'Beobachtende'], ['he', 'light', 'עוקבים']] as const) {
  test(`watchers fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    const key = await newIssue(page.request)
    await open(page, `/browse/${key}`, locale, theme)
    await page.getByRole('button', { name, exact: true }).click()
    await expect(page.getByRole('dialog')).toContainText('Ada Bello')
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
