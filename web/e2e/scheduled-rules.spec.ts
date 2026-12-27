import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { answerWith, open } from './helpers'

for (const [locale, theme, messages] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test(`schedules, tries and enables a rule in ${locale}`, async ({ page, isMobile }) => {
    await answerWith(page, createMockServer())
    if (isMobile) await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/projects/DEMO/rules/1', locale, theme)
    const button = (name: string) => page.getByRole('button', { name, exact: true })
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await button(messages['webhook.turnOff']).click()
    await expect(button(messages['webhook.turnOn'])).toBeVisible()
    await button(messages['automation.edit']).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(messages['automation.when']).selectOption('scheduled')
    await dialog.getByLabel(messages['automation.clock']).selectOption('08:45')
    await dialog.getByLabel(messages['schedule.zone']).selectOption('America/Los_Angeles')
    await dialog.getByRole('checkbox').first().uncheck()
    const jql = dialog.getByLabel(messages['search.jql'])
    await jql.fill('')
    await button(messages['action.save']).click()
    await expect(dialog.getByText(messages['automation.requireQuery'])).toBeVisible()
    await jql.fill('project = DEMO ORDER BY key ASC')
    await jql.press('Tab')
    expect(await dialog.evaluate((el) => [el, ...el.querySelectorAll('div')].every((x) => x.scrollWidth <= x.clientWidth))).toBe(true)
    await fits()
    await button(messages['action.save']).click()
    await expect(dialog).toHaveCount(0)
    await expect(page.getByRole('main')).toContainText('America/Los_Angeles')
    await button(messages['automation.tryNow']).click()
    await expect(page.locator('#rule-trial + [role=status]').getByRole('link', { name: 'DEMO-1', exact: true })).toBeVisible()
    await button(messages['webhook.turnOn']).click()
    await expect(page.getByRole('main')).toContainText(messages['automation.next'])
    await fits()
  })
}
