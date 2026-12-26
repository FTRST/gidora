import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { open } from './helpers'

const path = '/rest/api/3/resolution'
// All specs share the list, so each test adds entries of its own.
const unique = (word: string) => word + ' ' + crypto.randomUUID().slice(0, 8)
async function add(page: Page, name: string) {
  const reply = await page.request.post(path, { data: { name } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).id as string
}
const entry = (page: Page, name: string) => page.getByRole('main').getByRole('listitem').filter({ hasText: name })

test('add, edit and delete a resolution with a replacement', async ({ page }) => {
  await open(page, '/account')
  await page.getByRole('main').getByRole('link', { name: 'Resolutions' }).click()
  const main = page.getByRole('main')
  const dialog = page.getByRole('dialog')
  const name = unique('Duplicate')
  await main.getByRole('button', { name: 'Add resolution' }).click()
  await dialog.getByLabel('Name *').fill('DONE')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog.getByLabel('Name *')).toHaveAttribute('aria-invalid', 'true')
  await dialog.getByLabel('Name *').fill(name)
  await dialog.getByLabel('Description').fill('Another issue has it.')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, name)).toContainText('Another issue has it.')

  const renamed = unique('Copy')
  await entry(page, name).getByRole('button', { name: 'Edit resolution' }).click()
  await expect(dialog.getByLabel('Name *')).toHaveValue(name)
  await dialog.getByLabel('Name *').fill(renamed)
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, name)).toHaveCount(0)

  await entry(page, renamed).getByRole('button', { name: 'Delete' }).click()
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog.getByLabel('New resolution *')).toBeFocused()
  await expect(dialog.getByLabel('New resolution *')).toHaveAttribute('aria-invalid', 'true')
  await dialog.getByLabel('New resolution *').selectOption('1')
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(entry(page, renamed)).toHaveCount(0)
})

test('reorder and choose the default', async ({ page }) => {
  const [first, second] = [unique('First'), unique('Second')]
  const ids = [await add(page, first), await add(page, second)]
  expect((await page.request.put(path + '/move', { data: { ids, position: 'First' } })).status()).toBe(204)
  await open(page, '/resolutions')
  await entry(page, second).getByRole('button', { name: 'Move up' }).click()
  const order = async () => (await page.getByRole('main').getByRole('listitem').allTextContents())
    .flatMap(text => [first, second].filter(name => text.includes(name)))
  await expect.poll(order).toEqual([second, first])
  // Other specs need the default, so this request doesn't arrive.
  let sent: unknown
  await page.route('**' + path + '/default', route => {
    sent = route.request().postDataJSON()
    return route.fulfill({ status: 204 })
  })
  await entry(page, first).getByRole('button', { name: 'Make default' }).click()
  await expect.poll(() => sent).toEqual({ id: ids[0] })
})

test('names the deleted projects that still use a resolution', async ({ page }) => {
  const name = unique('Kept')
  await add(page, name)
  await open(page, '/resolutions')
  await page.route('**' + path + '/*?*', route => route.fulfill({ status: 409, json: { errors: { trash: 'OLD' } } }))
  await entry(page, name).getByRole('button', { name: 'Delete' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('New resolution *').selectOption('1')
  await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'OLD' })).toBeVisible()
})

for (const [locale, theme, addName, remove] of [
  ['en', 'dark', 'Add resolution', 'Delete'], ['de', 'light', 'Lösung hinzufügen', 'Löschen'], ['he', 'light', 'הוספת פתרון', 'מחיקה'],
] as const) {
  test('resolutions fit and are accessible in ' + locale, async ({ page }) => {
    const name = unique('Wide')
    await add(page, name)
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/resolutions', locale, theme)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await expect(entry(page, name)).toBeVisible()
    await fits()
    const dialog = page.getByRole('dialog')
    await entry(page, name).getByRole('button', { name: remove }).click()
    await expect(dialog.getByRole('combobox')).toBeVisible()
    await fits()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await page.getByRole('main').getByRole('button', { name: addName }).click()
    await expect(dialog.getByRole('textbox').first()).toBeVisible()
    await fits()
  })
}
