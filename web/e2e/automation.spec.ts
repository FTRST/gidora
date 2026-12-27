import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'

// In the mock's data, a rule changed DEMO-5 and commented on it.
let server: ReturnType<typeof createMockServer>
test.beforeEach(({ page }) => answerWith(page, server = createMockServer()))

// The comments stay in the page while the history is open.
const marks = (page: Page) => page.locator('[data-by-rule]').filter({ visible: true })
const send = (method: string, path: string, body: object) => server(new Request('http://localhost' + path, { method, body: JSON.stringify(body) }))

test('the history and the comments say what a rule did', async ({ page }) => {
  await open(page, '/browse/DEMO-5?activity=history')
  await expect(marks(page)).toHaveCount(1)
  await expect(marks(page)).toContainText('Automatic, by the rule')
  await expect(marks(page)).toContainText('Urgent issues go to Mei')
  expect((await send('PUT', '/rest/api/3/issue/DEMO-5', { fields: { summary: 'By hand' } })).status).toBe(204)
  await page.goto('/browse/DEMO-5?activity=history')
  await expect(page.locator('ol > li').filter({ hasText: 'By hand' })).toBeVisible()
  await expect(marks(page)).toHaveCount(1)
  await page.goto('/browse/DEMO-5')
  await expect(marks(page)).toContainText('Urgent issues go to Mei')
})

test('people who don’t administer the project see that it was a rule, but not which', async ({ page }) => {
  expect((await send('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })).status).toBe(200)
  await open(page, '/browse/DEMO-5?activity=history')
  await expect(marks(page)).toHaveText('Automatic, by a rule')
  await page.goto('/browse/DEMO-5')
  await expect(marks(page)).toHaveText('Automatic, by a rule')
})

for (const [locale, theme, text] of [['en', 'dark', 'Automatic'], ['de', 'light', 'Automatisch'], ['he', 'light', 'אוטומטי']] as const) {
  test(`marks of rules in ${locale}, ${theme}: fit the window and pass accessibility checks`, async ({ page }) => {
    const name = 'Datenschutzgrundverordnungskonforme'.repeat(2)
    expect((await send('PUT', '/rest/gidora/1/project/DEMO/rule/1', { version: 1, name })).status).toBe(200)
    await page.setViewportSize({ width: 320, height: 700 })
    for (const path of ['/browse/DEMO-5?activity=history', '/browse/DEMO-5']) {
      await open(page, path, locale, theme)
      await expect(marks(page)).toContainText(text)
      await expect(marks(page)).toContainText(name)
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}
