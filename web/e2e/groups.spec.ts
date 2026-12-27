import { expect, test } from '@playwright/test'
import { checkPage, choose, newIssue, open } from './helpers'

test('a group gives its members a role in a project', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]
  const [group, person] = [`Support ${crypto.randomUUID()}`, `Mei ${crypto.randomUUID()}`]
  const made = await page.request.post('/rest/api/3/user', { data: { displayName: person, emailAddress: `${crypto.randomUUID()}@example.com`, products: [] } })
  expect(made.ok()).toBe(true)
  const { accountId } = await made.json()

  await open(page, '/people')
  await page.getByRole('link', { name: 'Groups' }).click()
  await page.getByRole('button', { name: 'Add group' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill(group)
  await dialog.getByRole('button', { name: 'Add group' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(group)
  await expect(dialog).toBeHidden()
  const addPerson = page.getByRole('button', { name: 'Add to group' })
  await addPerson.click()
  await expect(dialog.getByLabel('Person')).toBeFocused()
  await dialog.getByRole('button', { name: 'Add to group' }).click()
  await expect(dialog.getByLabel('Person')).toHaveAccessibleDescription('Choose a person')
  await choose(dialog.getByLabel('Person'), person, { value: accountId })
  await dialog.getByRole('button', { name: 'Add to group' }).click()
  await expect(dialog).toBeHidden()
  await expect(addPerson).toBeFocused()
  await expect(page.locator('main').getByRole('status')).toContainText(`Added ${person}`)
  await expect(page.getByRole('listitem').filter({ hasText: person })).toBeVisible()

  await page.goto(`/projects/${key}`)
  await page.getByRole('button', { name: 'Give a group a role' }).click()
  await choose(dialog.getByLabel('Group'), group)
  await dialog.getByLabel('Project role').selectOption({ label: 'Viewer' })
  await dialog.getByRole('button', { name: 'Give a group a role' }).click()
  const member = page.getByRole('listitem').filter({ hasText: person })
  await expect(member).toContainText(/Viewer.* through .*Support/)
  await expect(member.getByRole('button')).toHaveCount(0)

  await page.goto('/people/groups')
  const row = page.getByRole('listitem').filter({ hasText: group })
  await expect(row).toContainText('Members: 1 · Projects: 1')
  await row.getByRole('button', { name: 'Rename group' }).click()
  await dialog.getByLabel('Name').fill('gidora-users')
  await dialog.getByRole('button', { name: 'Rename group' }).click()
  await expect(dialog).toContainText('Another group has this name.')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await dialog.getByRole('button', { name: /Discard/ }).click()
  await row.getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete group' }).click()
  await expect(row).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`groups fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    const made = await page.request.post('/rest/api/3/group', { data: { name: `${'x'.repeat(60)} ${crypto.randomUUID()}` } })
    const { groupId } = await made.json()
    for (const [path, content] of [['/people/groups', 'main li'], [`/people/groups/${groupId}`, 'main button']] as const) {
      await open(page, path, locale, theme)
      await expect(page.locator(content).first()).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await page.locator('main button').first().click()
    await expect(page.getByRole('dialog').getByRole('combobox')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
  })
}
