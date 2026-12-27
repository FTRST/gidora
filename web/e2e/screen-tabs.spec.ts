import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'

test('a second screen tab can be named with the keyboard', async ({ page }) => {
  await open(page, '/screens')
  await page.getByRole('button', { name: 'Copy' }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Add tab' }).press('Enter')
  await dialog.getByRole('textbox', { name: 'Tab name' }).last().fill('Details')
  await expect(dialog.getByRole('textbox', { name: 'Tab name' }).last()).toHaveValue('Details')
})
for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`tab controls fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/screens', locale, theme)
    await page.locator('main li').first().waitFor()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    await page.locator('main li').first().getByRole('button').first().click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('checkbox').first()).toBeVisible()
    expect(await dialog.evaluate(d => Math.max(d.scrollWidth - d.clientWidth, ...[...d.querySelectorAll('div')]
      .filter(e => getComputedStyle(e).overflowY === 'auto').map(e => e.scrollWidth - e.clientWidth)))).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}

test('tabs keep input and reveal a missing value on another tab', async ({ page }) => {
  const handle = createMockServer()
  const body = {
    action: 'update', id: '1', version: 1,
    tabs: [{ id: 1, name: 'Planning' }, { id: -1, name: 'Details' }],
    fields: [
      { key: 'duedate', create: true, edit: true, page: true, required: false, tabId: '1' },
      { key: 'labels', create: true, edit: true, page: true, required: true, tabId: '-1' },
    ],
  }
  const saved = await handle(new Request('http://localhost/rest/gidora/1/screens', { method: 'POST', body: JSON.stringify(body) }))
  expect(saved.status).toBe(204)
  await answerWith(page, handle)
  await open(page, '/browse/DEMO-1')
  const main = page.getByRole('main')
  await main.getByRole('tab', { name: 'Planning' }).press('ArrowRight')
  await expect(main.getByRole('tab', { name: 'Details' })).toBeFocused()
  await page.getByRole('button', { name: 'Create issue' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Summary').fill('Planning')
  const date = dialog.locator('input[type=date]').first()
  await date.fill('2027-01-14')
  await dialog.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(dialog.getByLabel('Labels *')).toBeFocused()
  await dialog.getByLabel('Labels *').fill('ready')
  await dialog.getByRole('tab', { name: /Details/ }).press('Home')
  await expect(date).toHaveValue('2027-01-14')
  await dialog.getByRole('tab', { name: 'Planning' }).press('End')
  await expect(dialog.getByLabel('Labels *')).toHaveValue('ready')
})
