import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'

test('look up fields by project and type with the keyboard', async ({ page }) => {
  await answerWith(page, createMockServer())
  await open(page, '/fields')
  await page.getByRole('link', { name: 'Fields by project' }).press('Enter')
  const main = page.getByRole('main')
  await expect(main.getByText('Summary', { exact: true })).toBeVisible()
  await main.getByRole('combobox').last().selectOption({ label: 'Bug' })
  await expect(main.getByText('Summary', { exact: true })).toBeVisible()
  await expect(page).toHaveURL(/type=2/)
})

test('a field links to the project and explains its requirement', async ({ page }) => {
  const server = createMockServer()
  await answerWith(page, server)
  async function write(method: string, path: string, body: object) {
    const response = await server(new Request('http://localhost/rest/api/3/' + path, { method, body: JSON.stringify(body) }))
    expect(response.ok).toBeTruthy()
    return response
  }
  const { id } = await (await write('POST', 'field', { name: 'Fabric', type: 'com.atlassian.jira.plugin.system.customfieldtypes:textfield' })).json()
  await write('PUT', 'config/fieldschemes/fields/parameters', { [id]: [{ schemeIds: [1], parameters: { isRequired: true } }] })
  await open(page, '/fields/' + id + '/settings')
  const main = page.getByRole('main')
  await main.getByRole('link', { name: /DEMO/ }).first().press('Enter')
  const row = main.getByRole('listitem').filter({ hasText: 'Fabric' })
  await expect(row).toContainText('Required · Field settings')
  await row.getByRole('link').press('Enter')
  await expect(main.getByRole('heading', { name: 'Projects with this field' })).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`project fields fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/fields/projects', locale, theme)
    await page.locator('main li').first().waitFor()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
