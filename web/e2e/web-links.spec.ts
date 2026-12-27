import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

test('add, edit and remove a web link with the keyboard', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}?activity=history`)
  const dialog = page.getByRole('dialog')
  await page.getByRole('button', { name: 'Add web link' }).press('Enter')
  const title = dialog.getByLabel('Title *')
  const address = dialog.getByLabel('Web address *')
  await expect(title).toBeFocused()
  await title.fill('Other.example')
  await page.keyboard.press('Escape')
  await dialog.getByRole('button', { name: 'Keep editing' }).click()
  await expect(title).toHaveValue('Other.example')
  await address.fill('https://user@example.org')
  await address.press('Enter')
  await expect(address).toHaveAttribute('aria-invalid', 'true')
  await address.fill('https://example.org/guide')
  await address.press('Enter')
  await expect(dialog).toBeHidden()
  const link = page.getByRole('link', { name: /Other.example/ })
  await expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  await expect(link).toContainText('example.org')
  await page.getByRole('button', { name: 'Edit web link' }).press('Enter')
  await title.fill('Updated guide')
  await title.press('Enter')
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('link', { name: /Updated guide/ })).toBeVisible()
  await page.getByRole('button', { name: 'Remove web link' }).press('Enter')
  await dialog.getByRole('button', { name: 'Remove web link' }).press('Enter')
  await expect(page.getByRole('heading', { name: 'Web links' })).toBeFocused()
  await expect(page.getByText('No web links yet.')).toBeVisible()
  await expect(page.locator('ol > li')).toHaveCount(4)
  await expect(page.locator('ol > li').last()).toContainText('Updated guide')
})

test('retry a failed list and keep API details when editing', async ({ page }) => {
  const key = await newIssue(page.request)
  const path = `/rest/api/3/issue/${key}/remotelink`
  const object = { title: 'Draft', url: 'https://example.org', status: { resolved: true } }
  expect((await page.request.post(path, { data: { globalId: 'guide', object } })).status()).toBe(201)
  await page.route('**' + path, (route) => route.abort(), { times: 1 })
  await open(page, `/browse/${key}`)
  const section = page.getByRole('region', { name: 'Linked issues' })
  await section.getByRole('button', { name: 'Try again' }).click()
  await section.getByRole('button', { name: 'Edit web link' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Title *').fill('Published')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  const result = await page.request.get(path + '?globalId=guide')
  expect((await result.json()).object).toEqual({ ...object, title: 'Published' })
})

for (const [locale, theme, edit] of [
  ['en', 'dark', 'Edit web link'],
  ['de', 'light', 'Weblink bearbeiten'],
  ['he', 'light', 'עריכת קישור לאתר'],
] as const) {
  test('web links fit and are accessible in ' + locale, async ({ page }) => {
    const key = await newIssue(page.request)
    const path = `/rest/api/3/issue/${key}/remotelink`
    const url = 'https://' + 'a'.repeat(55) + '.example.org/'
    const object = { title: 'עברית ' + 'x'.repeat(230), url, icon: { url16x16: url + 'icon' } }
    const requests: string[] = []
    page.on('request', (r) => { if (r.url().startsWith(url)) requests.push(r.url()) })
    expect((await page.request.post(path, { data: { object } })).status()).toBe(201)
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, `/browse/${key}`, locale, theme)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    const button = page.getByRole('button', { name: edit })
    await expect(button).toBeVisible()
    await fits()
    await button.click()
    await expect(page.getByRole('dialog').getByRole('textbox')).toHaveCount(2)
    await fits()
    expect(requests).toEqual([])
  })
}
