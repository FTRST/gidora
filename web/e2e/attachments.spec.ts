import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { readFile } from 'node:fs/promises'
import { newIssue, open } from './helpers'

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAGAAAABACAIAAABqVuVZAAAAi0lEQVR42u3XIRXAMAxF0eKxgrJZmbEKrZIKmIOhgH/W+04UXJKkbX3WEAACBAgQIEDHAa1xxw4gQIAAAQIECJBDERAgQIAAARKgeqB+WIAAAcoCEiBAgAABcklnLm9AgAClAwkQIECAAAECBCivaz7lAwgQIECAAAECBAjQ/4G8GoAAAQIkQIAKegHuekooqwyJmwAAAABJRU5ErkJggg==', 'base64')

test('add, open, refuse and delete files', async ({ page }) => {
  const key = await newIssue(page.request)
  // The limit of the server is higher.
  await page.route('**/rest/api/3/attachment/meta', (route) => route.fulfill({ json: { enabled: true, uploadLimit: 1024 } }))
  await open(page, '/browse/' + key)
  const files = page.getByRole('region', { name: 'Files' })
  const chooser = page.waitForEvent('filechooser')
  await files.getByRole('button', { name: 'Add files' }).click()
  await (await chooser).setFiles([
    { name: 'steps.txt', mimeType: 'text/plain', buffer: Buffer.from('Press the button.') },
    { name: 'large.txt', mimeType: 'text/plain', buffer: Buffer.alloc(1025) },
    { name: 'shop.png', mimeType: 'image/png', buffer: png },
  ])
  await expect(files.getByRole('alert')).toHaveText(/large\.txt.* is larger than .*1 kB/)
  await expect(files.getByRole('listitem')).toHaveCount(2)
  const picture = files.locator('img')
  await picture.scrollIntoViewIfNeeded()
  await expect.poll(() => picture.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(96)

  const download = page.waitForEvent('download')
  await files.getByRole('link', { name: 'steps.txt' }).click()
  const saved = await download
  expect(saved.suggestedFilename()).toBe('steps.txt')
  expect(await readFile(await saved.path(), 'utf8')).toBe('Press the button.')

  await files.getByRole('listitem').filter({ hasText: 'steps.txt' }).getByRole('button', { name: 'Delete file' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click()
  await expect(files.getByRole('listitem')).toHaveCount(1)
  await expect(files.getByRole('heading', { name: 'Files' })).toBeFocused()
  await page.getByRole('button', { name: 'History' }).click()
  await expect(page.getByRole('region', { name: 'Activity' }).getByText('steps.txt')).toHaveCount(2)
})

test('files chosen during an upload are added after it', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key)
  let release = () => {}
  const held = new Promise<void>((resolve) => { release = resolve })
  await page.route('**/attachments', async (route) => { await held; await route.continue() })
  const input = page.locator('input[type=file]')
  await input.setInputFiles({ name: 'one.txt', mimeType: 'text/plain', buffer: Buffer.from('1') })
  await input.setInputFiles({ name: 'two.txt', mimeType: 'text/plain', buffer: Buffer.from('2') })
  release()
  await expect(page.getByRole('region', { name: 'Files' }).getByRole('listitem')).toHaveCount(2)
})

test('a failed upload names the file', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key)
  await page.route('**/attachments', (route) => route.fulfill({ status: 500, json: { errorMessages: ['x'], errors: {} } }))
  await page.locator('input[type=file]').setInputFiles({ name: 'a.txt', mimeType: 'text/plain', buffer: Buffer.from('a') })
  await expect(page.getByText(/a\.txt.* couldn’t be added/)).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`files fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = await newIssue(page.request)
    for (const file of [{ name: 'a'.repeat(120) + '.txt', mimeType: 'text/plain', buffer: Buffer.from('a') }, { name: 'צילום מסך.png', mimeType: 'image/png', buffer: png }]) {
      expect((await page.request.post(`/rest/api/3/issue/${key}/attachments`, { multipart: { file } })).status()).toBe(200)
    }
    await open(page, '/browse/' + key, locale, theme)
    await expect(page.locator('main li a[id^=attachment]')).toHaveCount(2)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
