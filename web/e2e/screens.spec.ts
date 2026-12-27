import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

const path = '/rest/gidora/1/screens'

test('copy and arrange a screen with the keyboard', async ({ page }) => {
  await open(page, '/screens')
  const main = page.getByRole('main')
  await main.getByRole('button', { name: 'Copy' }).first().click()
  const dialog = page.getByRole('dialog')
  const name = crypto.randomUUID()
  await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill(name)
  const row = dialog.getByRole('listitem').nth(1)
  await row.getByRole('button', { name: 'Move up' }).press('Enter')
  await expect(dialog.getByRole('listitem').first()).toContainText('Assignee')
  await expect(dialog.getByRole('listitem').first().getByRole('button', { name: 'Move down' })).toBeFocused()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog.getByRole('button', { name: 'Keep editing' })).toBeVisible()
  await dialog.getByRole('button', { name: 'Discard', exact: true }).click()
  await expect(dialog).toBeHidden()
})

test('type override keeps the summary and enforces required labels', async ({ page }) => {
  const key = await newIssue(page.request)
  const issue = await (await page.request.get('/rest/api/3/issue/' + key)).json()
  const read = async () => (await page.request.get(path)).json()
  // Other specs may add or trash a custom field between the read and the write.
  async function change(body: object) {
    for (let attempt = 0; attempt < 5; attempt++) {
      const response = await page.request.post(path, { data: { version: (await read()).version, ...body } })
      if (response.status() === 409) continue
      expect(response.status(), await response.text()).toBe(204)
      return
    }
    throw new Error('The screen catalogue kept changing.')
  }
  const name = crypto.randomUUID()
  const fields = [{ key: 'labels', create: true, edit: true, page: false, required: true }]
  await change({ action: 'create', fields, name })
  const catalogue = await read()
  const id = catalogue.screens.find((s: { name: string }) => s.name === name).id
  await change({ action: 'assign', id, projectId: issue.fields.project.id, issueTypeId: '2' })
  await open(page, '/browse/' + key)
  await page.getByRole('button', { name: 'Create issue' }).click()
  const form = page.getByRole('dialog')
  await form.getByLabel('Summary').fill(name)
  await form.getByLabel('Type').selectOption({ label: 'Bug' })
  await expect(form.getByLabel('Labels *')).toBeVisible()
  await expect(form.getByLabel('Priority')).toHaveCount(0)
  await expect(form.getByLabel('Summary')).toHaveValue(name)
  await form.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(form.getByLabel('Labels *')).toBeFocused()
  await form.getByLabel('Labels *').fill('kept')
  await form.getByRole('button', { name: 'Create', exact: true }).click()
  const main = page.getByRole('main')
  await expect(main.getByRole('heading', { name })).toBeVisible()
  await expect(main.getByRole('button', { name: 'Edit: Labels' })).toHaveCount(0)
  await main.getByRole('button', { name: 'Edit all' }).click()
  await expect(form.getByLabel('Labels *')).toHaveValue('kept')
  await expect(form.getByLabel('Priority')).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`screens fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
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
