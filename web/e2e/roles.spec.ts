import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

test('create a role, save grants, discard changes and delete it', async ({ page }) => {
  const name = 'Review ' + crypto.randomUUID()
  await open(page, '/people')
  await page.getByRole('link', { name: 'Roles' }).click()
  await page.getByRole('button', { name: 'Add role' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill(name)
  await expect(dialog.getByRole('checkbox', { name: /Browse projects/ })).toBeDisabled()
  await dialog.getByRole('checkbox', { name: /Add comments/ }).check()
  await dialog.getByRole('button', { name: 'Save' }).click()
  const row = page.getByRole('listitem').filter({ hasText: name })
  await row.getByRole('button', { name: 'Edit role' }).click()
  await expect(dialog.getByRole('checkbox', { name: /Add comments/ })).toBeChecked()
  await dialog.getByLabel('Name').fill('Other')
  await page.keyboard.press('Escape')
  await dialog.getByRole('button', { name: /Discard/ }).click()
  await row.getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(row).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`roles fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    await open(page, '/people/roles', locale, theme)
    const edit = page.locator('main li button').first()
    await expect(edit).toBeVisible()
    for (const editor of [false, true]) {
      if (editor) {
        await edit.click()
        await expect(page.getByRole('checkbox').first()).toBeVisible()
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}

test('assign a custom role and move its members before deleting it', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]
  const name = 'Review ' + crypto.randomUUID()
  const role = await page.request.post('/rest/api/3/role', { data: { name } })
  expect(role.ok()).toBe(true)
  const person = await page.request.post('/rest/api/3/user', {
    data: { displayName: 'Mei Tanaka', emailAddress: `mei-${crypto.randomUUID()}@example.com`, products: [] },
  })
  expect(person.ok()).toBe(true)
  const { accountId } = await person.json()
  await open(page, '/projects/' + key)
  await page.getByRole('button', { name: 'Add member' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Person').selectOption(accountId)
  await dialog.getByLabel('Project role').selectOption(name)
  await dialog.getByRole('button', { name: 'Add member' }).click()
  await expect(page.getByRole('listitem').getByText(name, { exact: true })).toBeVisible()
  await page.goto('/people/roles')
  const row = page.getByRole('listitem').filter({ hasText: name })
  await row.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByText(/Memberships using this role: 1/)).toBeVisible()
  const remove = dialog.getByRole('button', { name: 'Delete' })
  await remove.click()
  const replacement = dialog.getByLabel('Move members to')
  await expect(replacement).toBeFocused()
  await replacement.selectOption({ label: 'Viewer' })
  await remove.click()
  await expect(row).toHaveCount(0)
  await page.goto('/projects/' + key)
  await expect(page.getByText(/Mei Tanaka · Viewer/)).toBeVisible()
})
