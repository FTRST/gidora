import { expect, test } from '@playwright/test'
import { checkPage, choose, newIssue, open, searchOptions } from './helpers'

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`member search by keyboard in ${locale}, ${theme}`, async ({ page }) => {
    const issue = await newIssue(page.request)
    await page.setViewportSize({ width: 320, height: 600 })
    await open(page, '/projects/' + issue.split('-')[0], locale, theme)
    await page.route('**/rest/api/3/user/search?*', route => route.fulfill({ json: [{ accountId: 'mei', displayName: 'Mei Tanaka' }] }))
    await page.locator('main section:has([id^="member-"]) > button').first().click()
    const dialog = page.getByRole('dialog')
    const box = dialog.getByRole('combobox').first()
    await box.click()
    const option = dialog.getByRole('option', { name: 'Mei Tanaka' })
    await expect(option).toBeVisible()
    // Typing brings a button that makes the field narrower. The list follows.
    await box.fill('mei')
    await expect(option).toBeVisible()
    await expect.poll(async () => {
      const [field, list] = await Promise.all([box, dialog.getByRole('listbox').locator('..')].map((l) => l.boundingBox()))
      return Math.abs(field!.x - list!.x) + Math.abs(field!.width - list!.width)
    }).toBeLessThan(1)
    await box.press('ArrowDown')
    await expect(box).toBeFocused()
    await expect(box).toHaveAttribute('aria-activedescendant', (await option.getAttribute('id'))!)
    await checkPage(page)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
    await box.press('Enter')
    await expect(box).toHaveValue('Mei Tanaka')
    await box.click()
    await box.press('Escape')
    await expect(dialog.getByRole('listbox')).toBeHidden()
    await expect(dialog).toBeVisible()
    await box.press('Escape')
    await expect(dialog.locator('[data-keep]')).toBeFocused()
  })
}

test('an old answer never replaces a newer one, and a failed search can be repeated', async ({ page }) => {
  const issue = await newIssue(page.request)
  await open(page, '/projects/' + issue.split('-')[0])
  let release = () => {}
  const held = new Promise<void>((resolve) => { release = resolve })
  let broken = true
  await page.route('**/rest/api/3/user/search?*', async (route) => {
    const query = new URL(route.request().url()).searchParams.get('query')
    if (query === 'slow') await held
    if (query === 'broken' && broken) return route.abort()
    await route.fulfill({ json: query ? [{ accountId: query, displayName: 'Found by ' + query }] : [] }).catch(() => {})
  })
  await page.getByRole('button', { name: 'Add member' }).click()
  const dialog = page.getByRole('dialog')
  const person = dialog.getByRole('combobox', { name: 'Person' })
  await person.click()
  await expect(dialog.getByText('Nobody found that you can see')).toBeVisible()
  const asked = page.waitForRequest('**/user/search?*query=slow*')
  await person.fill('slow')
  await asked
  await person.fill('fast')
  await expect(searchOptions(person)).toHaveText(['Found by fast'])
  release()
  await person.fill('broken')
  await expect(dialog.getByText('Found by slow')).toHaveCount(0)
  const again = dialog.getByRole('button', { name: 'Try again' })
  await expect(again).toBeVisible()
  broken = false
  await again.click()
  await expect(person).toBeFocused()
  await expect(searchOptions(person)).toHaveText(['Found by broken'])

  // Text that nobody chose isn't sent.
  await dialog.getByRole('button', { name: 'Add member' }).click()
  await expect(person).toBeFocused()
  await expect(person).toHaveAccessibleDescription('Choose one from the list.')
  await choose(person, 'fast', { name: 'Found by fast' })
  await expect(person).toHaveAccessibleDescription('')
})

test('the log finds what someone did who has left', async ({ page }) => {
  const [name, email] = ['Mei Tanaka', `mei-${crypto.randomUUID()}@example.com`]
  const made = await page.request.post('/rest/api/3/user', { data: { displayName: name, emailAddress: email, products: [] } })
  const { accountId } = await made.json()
  expect((await page.request.put('/rest/gidora/1/people/' + accountId, { data: { active: false } })).ok()).toBe(true)
  await open(page, '/people/audit')
  const person = page.getByRole('combobox', { name: 'Person' })
  await choose(person, email, { value: accountId })
  await expect(person).toHaveValue(new RegExp(name))
  await page.locator('main').getByRole('button', { name: 'Search', exact: true }).click()
  await expect(page).toHaveURL(new RegExp('actor=' + accountId))
  await expect(page.getByText('No matching entries')).toBeVisible()
})
