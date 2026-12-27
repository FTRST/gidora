import { expect, test } from '@playwright/test'
import { checkPage, newIssue, open } from './helpers'

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`member search by keyboard in ${locale}, ${theme}`, async ({ page }) => {
    const issue = await newIssue(page.request)
    await page.setViewportSize({ width: 320, height: 600 })
    await open(page, '/projects/' + issue.split('-')[0], locale, theme)
    await page.route('**/rest/api/3/user/search?*', route => route.fulfill({ json: [{ accountId: 'mei', displayName: 'Mei Tanaka' }] }))
    await page.locator('main section:has([id^="member-"]) > button').first().click()
    const dialog = page.getByRole('dialog')
    const box = dialog.getByRole('combobox').first()
    await box.click()
    const option = dialog.getByRole('option', { name: 'Mei Tanaka' })
    await expect(option).toBeVisible()
    await box.press('ArrowDown')
    await expect(box).toBeFocused()
    await expect(box).toHaveAttribute('aria-activedescendant', (await option.getAttribute('id'))!)
    await checkPage(page)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
    await box.press('Enter')
    await expect(box).toHaveValue('Mei Tanaka')
    await box.click()
    await box.press('Escape')
    await expect(dialog.getByRole('listbox')).toBeHidden()
    await expect(dialog).toBeVisible()
    await box.press('Escape')
    await expect(dialog.locator('[data-keep]')).toBeFocused()
  })
}
