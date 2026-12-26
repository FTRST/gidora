import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { createInterface } from 'node:readline'
import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import en from '../src/locales/en.json' with { type: 'json' }
import de from '../src/locales/de.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { open } from './helpers'

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`Jira import in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    test.setTimeout(120000)
    const t = { en, de, he }[locale]
    const child = spawn('go', ['run', '../internal/jira/jiratest/browser'], { stdio: ['pipe', 'pipe', 'inherit'] })
    const exited = once(child, 'exit')
    const password = crypto.randomUUID()
    child.stdin.write(password + '\n')
    try {
      const lines = createInterface({ input: child.stdout })
      const [origin] = await Promise.race([once(lines, 'line'), exited.then(() => { throw new Error('Import server stopped') })])
      await page.context().clearCookies()
      const login = await page.request.post(origin + '/rest/gidora/1/session', { data: { email: 'ada@example.com', password } })
      expect(login.ok()).toBe(true)
      if (isMobile) await page.setViewportSize({ width: 320, height: 720 })
      const audit = async () => {
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
      }
      const button = (name: string) => page.getByRole('button', { name, exact: true })
      const token = page.getByLabel(t['jira.token'], { exact: true })
      await open(page, origin + '/people/jira-import', locale, theme)
      await page.getByLabel(t['jira.site'], { exact: true }).fill(`https://test-${crypto.randomUUID()}.atlassian.net`)
      await page.getByLabel(t['jira.email'], { exact: true }).fill('ada@example.com')
      await token.fill(crypto.randomUUID())
      await audit()
      await button(t['jira.list']).click()
      await page.getByRole('checkbox', { name: /SHOP/ }).check()
      await expect(token).toHaveValue('')
      await audit()
      await token.fill(crypto.randomUUID())
      // Hold the first poll so even a fast run shows its progress during axe.
      const observeProgress = async (start: () => Promise<void>) => {
        const path = '**/rest/gidora/1/jira-import'
        let release!: () => void
        const hold = new Promise<void>((resolve) => { release = resolve })
        await page.route(path, async (route) => {
          if (route.request().method() === 'GET') await hold
          await route.continue()
        })
        try {
          await start()
          await expect(button(t['jira.stop'])).toBeVisible()
          await audit()
        } finally {
          release()
          await page.unroute(path)
        }
      }
      await observeProgress(() => button(t['jira.check']).click())
      const mei = page.getByLabel(/Mei Tanaka/)
      await mei.fill('ada@example.com')
      await button(t['jira.match']).click()
      await expect(page.locator('#jira').getByText('Ada Bello', { exact: true })).toBeVisible()
      await audit()
      await token.fill(crypto.randomUUID())
      await button(t['jira.start']).click()
      const dialog = page.getByRole('dialog')
      await expect(dialog).toContainText(t['jira.confirm'])
      await audit()
      await observeProgress(() => dialog.getByRole('button', { name: t['jira.start'] }).click())
      await expect(page.getByRole('link', { name: 'SHOP', exact: true })).toHaveAttribute('href', '/projects/SHOP')
      await audit()
    } finally {
      child.stdin.end()
      await exited
    }
  })
}
