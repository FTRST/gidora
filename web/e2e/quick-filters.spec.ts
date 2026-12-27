import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { newIssue, open } from './helpers'

test('a quick filter belongs to the board and survives a reload', async ({ page }) => {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  await open(page, `/projects/${key}/boards`)
  const main = page.locator('main')
  await main.getByRole('button', { name: /^Quick filters/ }).click()
  await main.getByRole('button', { name: 'Add quick filter' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name *').fill('Tasks only')
  const query = dialog.getByLabel('JQL query')
  await query.fill('type =')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(query).toHaveAttribute('aria-invalid', 'true')
  await query.fill('type = Task')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(main.getByText('Tasks only', { exact: true })).toBeVisible()
  await main.getByRole('button', { name: 'Add quick filter' }).click()
  await dialog.getByLabel('Name *').fill('Bugs only')
  await query.fill('type = Bug')
  await dialog.getByRole('button', { name: 'Save' }).click()
  const rows = main.locator('ol > li')
  await rows.last().getByRole('button', { name: 'Up one place' }).press('Enter')
  await expect(rows.first()).toContainText('Bugs only')
  await page.goto(`/board?project=${key}`)
  const card = main.locator('[data-card]')
  await expect(card).toHaveCount(1)
  const toggle = main.getByRole('button', { name: 'Tasks only' })
  await toggle.press('Space')
  await expect(page).toHaveURL(/quick=\d+/)
  await expect(toggle).toHaveAttribute('aria-pressed', 'true')
  await expect(toggle).toBeFocused()
  await expect(main.getByText(/0 shown out of 1/).filter({ visible: true }).first()).toBeVisible()
  await expect(card).toHaveCount(0)
  await page.reload()
  await expect(toggle).toHaveAttribute('aria-pressed', 'true')
  await expect(card).toHaveCount(0)
  const bugs = main.getByRole('button', { name: 'Bugs only' })
  await bugs.click()
  await expect(bugs).toHaveAttribute('aria-pressed', 'true')
  await expect(toggle).toHaveAttribute('aria-pressed', 'true')
  await expect(card).toHaveCount(0)
  await toggle.click()
  await expect(card).toHaveCount(1)
  await expect(bugs).toHaveAttribute('aria-pressed', 'true')
})

for (const [locale, theme, text] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test('quick filters fit and are accessible in ' + locale, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const key = (await newIssue(page.request)).split('-')[0]!
    const board = await page.request.post(`/rest/gidora/1/project/${key}/boards`, { data: { name: 'Extra' } })
    const { id } = await board.json()
    const name = 'Reparaturwerkstatt'.repeat(5)
    const made = await page.request.post(`/rest/gidora/1/board/${id}/quickfilter`, { data: { name, jql: 'type = Bug' } })
    expect(made.status()).toBe(201)
    await open(page, `/projects/${key}/boards`, locale, theme)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await page.getByRole('button', { name: text['quick.title'] }).last().click()
    await page.getByRole('button', { name: text['quick.edit'] }).click()
    await expect(page.getByRole('dialog').getByRole('textbox').first()).toHaveValue(name)
    await fits()
    await page.keyboard.press('Escape')
    for (const path of ['board', 'backlog']) {
      await page.goto(`/${path}?project=${key}&board=${id}`)
      await expect(page.getByRole('button', { name })).toBeVisible()
      await fits()
    }
  })
}
