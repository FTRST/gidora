import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { answerWith, open } from './helpers'

for (const [locale, theme, messages] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test(`rule messages in ${locale}`, async ({ page, isMobile }) => {
    await answerWith(page, createMockServer())
    if (isMobile) await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/projects/DEMO/rules/1', locale, theme)
    const button = (name: string) => page.getByRole('button', { name, exact: true })
    await button(messages['automation.edit']).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel(messages['search.jql']).fill('project = DEMO')
    const kind = dialog.getByLabel(messages['actions.new'])
    await kind.selectOption('notify')
    await dialog.getByLabel(messages['issue.reporter'], { exact: true }).press('Space')
    const text = dialog.getByLabel(messages['automation.message'], { exact: true })
    await text.fill('{issue.description}')
    await button(messages['actions.add']).click()
    await expect(dialog.getByText(messages['automation.badMessage'])).toBeVisible()
    await text.fill('<b>{issue.key}</b>')
    await button(messages['actions.add']).click()
    await kind.selectOption('request')
    await dialog.getByLabel(messages['webhook.url']).fill('https://example.com/path?private=1')
    await dialog.getByLabel(messages['webhook.ownSecret']).fill('only for this test')
    expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    await button(messages['actions.add']).click()
    await button(messages['action.save']).click()
    await expect(dialog).toHaveCount(0)
    const main = page.getByRole('main')
    await expect(main).toContainText('example.com')
    await expect(main).toContainText('<b>{issue.key}</b>')
    await expect(main).not.toContainText('only for this test')
    await main.getByLabel(messages['links.find']).fill('DEMO-1')
    await expect(main.getByLabel(messages['issue.title'] + ' *')).toHaveValue('DEMO-1')
    await button(messages['automation.tryNow']).click()
    const preview = page.locator('#rule-trial + [role=status]')
    await expect(preview).toContainText(messages['automation.wouldNotify'])
    await expect(preview).toContainText('example.com')
    await expect(preview).not.toContainText('private=1')
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
