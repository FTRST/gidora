import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext } from '@playwright/test'
import { open } from './helpers'

const schemes = '/rest/api/3/permissionscheme'
async function setup(request: APIRequestContext) {
  const name = 'Review ' + crypto.randomUUID()
  const field = await (await request.post('/rest/api/3/field', {
    data: { name, type: 'com.atlassian.jira.plugin.system.customfieldtypes:multiuserpicker' },
  })).json()
  const scheme = await (await request.post(schemes, { data: { name } })).json()
  return { name, field: field.id as string, id: scheme.id as number }
}

test('choose the scheme for future projects', async ({ page, request, isMobile }) => {
  const current = (await (await request.get(schemes + '?expand=permissions')).json()).permissionSchemes[0]
  const name = 'Copy ' + crypto.randomUUID()
  await request.post(schemes, { data: { name, permissions: current.permissions } })
  await open(page, '/people/permissions')
  const item = page.getByRole('listitem').filter({ hasText: name })
  await item.getByRole('button', { name: 'Make default' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('New projects')
  // Both browser projects share the server. Only one should switch the global default.
  if (isMobile) {
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    return expect(item.getByRole('button', { name: 'Make default' })).toBeVisible()
  }
  try {
    await dialog.getByRole('button', { name: 'Make default' }).click()
    await expect(item).toContainText('Default for new projects')
    await expect(item.getByRole('button', { name: 'Delete' })).toHaveCount(0)
  } finally {
    await request.put(`/rest/gidora/1/permissionscheme/${current.id}/default`)
  }
})

test('grant an issue permission to people in a field', async ({ page }) => {
  const { name, field, id } = await setup(page.request)
  await open(page, '/people/permissions/' + id)
  await page.getByRole('button', { name: 'Give permissions' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Who gets them').selectOption('userCustomField')
  await expect(dialog).toContainText('Anyone who can edit')
  await expect(dialog.getByRole('checkbox', { name: 'Browse projects' })).toBeDisabled()
  await dialog.getByLabel('People field').selectOption(field)
  await dialog.getByRole('checkbox', { name: 'Edit issues' }).check()
  await dialog.getByRole('button', { name: 'Give permissions' }).click()
  await expect(dialog).toBeHidden()
  await page.reload()
  await expect(page.locator('main li').filter({ hasText: 'Edit issues' })).toContainText(name)
  await page.goto('/fields')
  const row = page.getByRole('listitem').filter({ hasText: name })
  await row.getByRole('button', { name: 'Move to trash' }).click()
  await dialog.getByRole('button', { name: 'Move to trash' }).click()
  await row.getByRole('button', { name: 'Delete permanently' }).click()
  await expect(dialog).toContainText('permission schemes (1)')
  await dialog.getByRole('textbox').fill(name)
  await dialog.getByRole('button', { name: 'Delete permanently' }).click()
  await expect(row).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`people field fits at 320px in ${locale} ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 640 })
    const { name, field, id } = await setup(page.request)
    await open(page, '/people/permissions', locale, theme)
    await page.getByRole('listitem').filter({ hasText: name }).getByRole('button').first().click()
    await expect(page.getByRole('dialog')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    await page.goto('/people/permissions/' + id)
    const give = { en: 'Give permissions', de: 'Berechtigungen erteilen', he: 'הענקת הרשאות' }
    await page.getByRole('button', { name: give[locale] }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('combobox').first().selectOption('userCustomField')
    await dialog.getByRole('combobox').last().selectOption(field)
    expect(await dialog.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    await page.request.post('/rest/api/3/field/' + field + '/trash')
    await page.request.delete('/rest/api/3/field/' + field)
  })
}
