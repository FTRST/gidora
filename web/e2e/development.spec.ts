import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test('development fits and is accessible in ' + locale, async ({ page }) => {
    const handle = createMockServer()
    await answerWith(page, handle)
    const commits = Array.from({ length: 11 }, (_, i) => ({
      id: String(i), displayId: String(i), message: 'Change ' + i, author: { name: 'Mei Tanaka' },
      fileCount: 1, updateSequenceId: i, issueKeys: ['DEMO-1'], url: 'https://example.org/' + i,
      authorTimestamp: new Date(Date.UTC(2026, 10, i + 1)).toISOString(),
    }))
    const sent = await handle(new Request('https://example.org/rest/devinfo/0.10/bulk', {
      method: 'POST', headers: { Authorization: 'Bearer mock-development' },
      body: JSON.stringify({ repositories: [{ id: 'shop', name: 'Shop', url: 'https://example.org', updateSequenceId: 1, commits }] }),
    }))
    expect(sent.status).toBe(202)
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/browse/DEMO-1', locale, theme)
    const section = page.locator('[data-development]')
    await expect(section.getByRole('link').first()).toContainText('Change 10')
    await expect(section.getByRole('link').first()).toHaveAttribute('rel', 'noopener noreferrer')
    await section.getByRole('button').press('Enter')
    await expect(section.getByRole('link').last()).toContainText('Change 0')
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}

test('a failure leaves the issue usable and can be retried', async ({ page }) => {
  await answerWith(page, createMockServer())
  await page.route('**/development*', route => route.fulfill({ status: 503 }), { times: 1 })
  await open(page, '/browse/DEMO-1')
  await expect(page.locator('h1')).toBeVisible()
  await page.locator('[data-development]').getByRole('button').click()
  await expect(page.locator('[data-development]')).toHaveCount(0)
})
