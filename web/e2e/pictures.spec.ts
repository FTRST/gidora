import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { doc, newIssue, open, paragraph } from './helpers'

const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAGAAAABACAIAAABqVuVZAAAAi0lEQVR42u3XIRXAMAxF0eKxgrJZmbEKrZIKmIOhgH/W+04UXJKkbX3WEAACBAgQIEDHAa1xxw4gQIAAAQIECJBDERAgQIAAARKgeqB+WIAAAcoCEiBAgAABcklnLm9AgAClAwkQIECAAAECBCivaz7lAwgQIECAAAECBAjQ/4G8GoAAAQIkQIAKegHuekooqwyJmwAAAABJRU5ErkJggg==', 'base64')
const shot = (name = 'shop.png') => ({ name, mimeType: 'image/png', buffer: png })
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const box = (page: Page, name = en['comment.text']) => page.getByRole('textbox', { name, exact: true })
const about = (page: Page) => page.getByRole('textbox', { name: en['editor.pictureText'] })
const picture = (id: string, alt?: string) => ({ type: 'mediaSingle', attrs: { layout: 'center' }, content: [{ type: 'media', attrs: { type: 'file', id, collection: '', ...(alt && { alt }) } }] })
const described = (id: string, alt: string) => ({ type: 'mediaSingle', content: [{ type: 'media', attrs: { type: 'file', id, alt } }] })

async function addFile(page: Page, key: string, name?: string): Promise<string> {
  const reply = await page.request.post(`/rest/api/3/issue/${key}/attachments`, { multipart: { file: shot(name) } })
  expect(reply.status()).toBe(200)
  return (await reply.json())[0].id
}
async function describe(page: Page, key: string, ...content: object[]) {
  expect((await page.request.put('/rest/api/3/issue/' + key, { data: { fields: { description: doc(...content) } } })).status()).toBe(204)
}
/** Opens the form for a comment on a new issue. */
async function comment(page: Page) {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key)
  await button(page, 'Add comment').click()
  await expect(box(page)).toBeFocused()
  return key
}
async function choose(page: Page, ...files: ReturnType<typeof shot>[]) {
  const chooser = page.waitForEvent('filechooser')
  await button(page, 'Add a picture').click()
  await (await chooser).setFiles(files)
}
/** Pastes or drops files, as a browser does. */
const give = (page: Page, how: 'paste' | 'drop', file: ReturnType<typeof shot>, text = '', name?: string) =>
  box(page, name).evaluate((target, { how, name, mimeType, data, text }) => {
    const transfer = new DataTransfer()
    transfer.items.add(new File([Uint8Array.from(atob(data), (c) => c.charCodeAt(0))], name, { type: mimeType }))
    if (text) transfer.setData('text/plain', text)
    const { left, top } = target.getBoundingClientRect()
    const common = { bubbles: true, cancelable: true }
    target.dispatchEvent(how === 'paste' ? new ClipboardEvent('paste', { ...common, clipboardData: transfer }) : new DragEvent('drop', { ...common, dataTransfer: transfer, clientX: left + 20, clientY: top + 20 }))
  }, { how, name: file.name, mimeType: file.mimeType, data: file.buffer.toString('base64'), text })

test('pictures are chosen, described and saved', async ({ page }) => {
  const key = await comment(page)
  await box(page).pressSequentially('Look:')
  await choose(page, shot('one.png'), shot('two.png'))
  await expect(box(page).locator('img')).toHaveCount(2)
  await expect(page.getByText(en['editor.pictureNote'])).toBeVisible()
  // The cursor is still where it was.
  await box(page).pressSequentially(' both')
  await about(page).fill('The shop')
  await page.keyboard.press('Enter')
  await expect(about(page)).toBeFocused()
  await expect(about(page)).toHaveValue('')
  await about(page).fill('The cart')
  await button(page, 'Done').click()
  await expect(box(page)).toBeFocused()
  await expect(about(page)).toHaveCount(0)
  await box(page).pressSequentially('Agreed?')
  await button(page, 'Add comment').click()

  const saved = page.locator('[data-comment]')
  await expect(saved.getByRole('img')).toHaveCount(2)
  await expect(saved.getByRole('link', { name: 'The shop' })).toHaveAttribute('href', /\/attachment\/content\/\d+$/)
  const image = saved.getByRole('img', { name: 'The cart' })
  await image.scrollIntoViewIfNeeded()
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(96)
  await expect(page.getByRole('region', { name: 'Files' }).getByRole('listitem')).toHaveCount(2)
  const { comments } = await (await page.request.get(`/rest/api/3/issue/${key}/comment`)).json()
  const { attachment } = (await (await page.request.get(`/rest/api/3/issue/${key}?fields=attachment`)).json()).fields
  const id = (name: string) => attachment.find((file: { filename: string }) => file.filename === name).id
  expect(comments[0].body.content).toMatchObject([paragraph('Look: both'), described(id('one.png'), 'The shop'), described(id('two.png'), 'The cart'), paragraph('Agreed?')])
})

test('pictures are pasted and dropped', async ({ page }) => {
  await comment(page)
  await give(page, 'paste', shot())
  await expect(box(page).locator('img')).toHaveCount(1)
  await give(page, 'drop', shot())
  await expect(box(page).locator('img')).toHaveCount(2)
  // A spreadsheet sends its cells as text and as a picture.
  await give(page, 'paste', shot(), 'cells')
  await expect(box(page)).toContainText('cells')
  await expect(box(page).locator('img')).toHaveCount(2)
  await give(page, 'drop', { name: 'a.svg', mimeType: 'image/svg+xml', buffer: Buffer.from('<svg/>') })
  await expect(page.getByRole('alert').getByText(/a\.svg.* isn’t a PNG, JPEG or GIF picture/)).toBeVisible()
  await expect(box(page).locator('img')).toHaveCount(2)
  await expect(page.getByRole('region', { name: 'Files' }).getByRole('listitem')).toHaveCount(2)
})

test('a picture is selected, described and deleted with the keyboard', async ({ page }) => {
  const key = await newIssue(page.request)
  await describe(page, key, paragraph('Above'), picture(await addFile(page, key), 'Old'), paragraph('Below'))
  await open(page, '/browse/' + key)
  await button(page, 'Edit: Description').click()
  const text = box(page, 'Description')
  await text.getByText('Above').click()
  await expect(about(page)).toHaveCount(0)
  await page.keyboard.press('End')
  await page.keyboard.press('ArrowRight')
  await expect(about(page)).toHaveValue('Old')
  await about(page).focus()
  await page.keyboard.press('ControlOrMeta+a')
  await page.keyboard.type('New')
  await page.keyboard.press('Escape')
  await expect(text).toBeFocused()
  await expect(text.getByRole('img', { name: 'New' })).toBeVisible()
  await button(page, 'Save').click()
  await expect(page.getByRole('main').getByRole('link', { name: 'New' })).toBeVisible()

  await button(page, 'Edit: Description').click()
  await text.getByText('Above').click()
  await page.keyboard.press('End')
  await page.keyboard.press('ArrowRight')
  await expect(about(page)).toHaveValue('New')
  await page.keyboard.press('Delete')
  await expect(text.locator('img')).toHaveCount(0)
  await expect(text).toContainText('Below')
})

test('a text waits for its picture, and a failure keeps the text', async ({ page }) => {
  await comment(page)
  let release = () => {}
  const held = new Promise<void>((resolve) => { release = resolve })
  await page.route('**/attachments', async (route) => { await held; await route.fulfill({ status: 500, json: { errorMessages: ['x'], errors: {} } }) })
  await box(page).pressSequentially('Keep this')
  await choose(page, shot())
  await expect(page.getByRole('status').filter({ hasText: /Adding .*shop\.png/ })).toBeVisible()
  await button(page, 'Add comment').click()
  await expect(page.getByText(en['editor.pictureWait'])).toBeVisible()
  await expect(page.locator('[data-comment]')).toHaveCount(0)
  release()
  await expect(page.getByRole('alert').getByText(/shop\.png.* couldn’t be added/)).toBeVisible()
  await expect(page.getByText(en['editor.pictureWait'])).toHaveCount(0)
  await expect(box(page)).toContainText('Keep this')

  await page.unroute('**/attachments')
  await choose(page, shot())
  await expect(box(page).locator('img')).toHaveCount(1)
  await expect(page.getByText(/couldn’t be added/)).toHaveCount(0)
  await button(page, 'Add comment').click()
  await expect(page.locator('[data-comment] img')).toHaveCount(1)
})

test('a deleted picture leaves its description, and the text can be saved', async ({ page }) => {
  const key = await newIssue(page.request)
  await describe(page, key, picture(await addFile(page, key), 'The red button'), paragraph('Below'))
  await open(page, '/browse/' + key)
  const main = page.getByRole('main')
  await expect(main.getByRole('img', { name: 'The red button' })).toBeVisible()
  await button(page, 'Delete file').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText(en['attachment.deletePicture'])
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(main.getByText('The red button')).toBeVisible()
  await expect(main.getByText(en['richText.pictureGone'])).toBeVisible()
  await expect(main.getByRole('img', { name: 'The red button' })).toHaveCount(0)

  await page.reload()
  await expect(main.getByText(en['richText.pictureGone'])).toBeVisible()
  await button(page, 'Edit: Description').click()
  await box(page, 'Description').getByText('Below').click()
  await page.keyboard.press('End')
  await page.keyboard.type(' more')
  await button(page, 'Save').click()
  await expect(main.getByText('Below more')).toBeVisible()
  await expect(main.getByText('The red button')).toBeVisible()
})

test('someone who can’t add files gets no pictures, but keeps those that are there', async ({ page }) => {
  const key = await newIssue(page.request)
  await describe(page, key, picture(await addFile(page, key), 'Mine'), paragraph('Below'))
  await page.route('**/mypermissions?*', async (route) => {
    const reply = await route.fetch()
    const body = await reply.json()
    if (body.permissions.CREATE_ATTACHMENTS) body.permissions.CREATE_ATTACHMENTS.havePermission = false
    await route.fulfill({ response: reply, json: body })
  })
  await open(page, '/browse/' + key)
  await button(page, 'Edit: Description').click()
  await expect(box(page, 'Description').getByRole('img', { name: 'Mine' })).toBeVisible()
  await expect(button(page, 'Mention someone')).toBeVisible()
  await expect(button(page, 'Add a picture')).toHaveCount(0)
  await button(page, 'Cancel').click()
  await button(page, 'Add comment').click()
  await give(page, 'paste', shot())
  await expect(page.getByText(en['editor.pictureDenied'])).toBeVisible()
  await expect(box(page).locator('img')).toHaveCount(0)
})

test('a picture of another issue is not pasted', async ({ page }) => {
  await comment(page)
  const html = `<p>Before</p><div data-picture='${JSON.stringify(picture('1', 'Elsewhere'))}'></div>`
  await box(page).evaluate((target, html) => {
    const transfer = new DataTransfer()
    transfer.setData('text/html', html)
    target.dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: transfer }))
  }, html)
  await expect(page.getByText(en['editor.pictureElsewhere'])).toBeVisible()
  await expect(box(page)).toContainText('Elsewhere')
  await expect(box(page).locator('.picture')).toHaveCount(0)
})

for (const [locale, theme, t] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test(`pictures fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const key = await newIssue(page.request)
    const gone = await addFile(page, key)
    await describe(page, key, picture(await addFile(page, key, 'a'.repeat(100) + '.png')), picture(gone, 'כפתור '.repeat(30)))
    expect((await page.request.delete('/rest/api/3/attachment/' + gone)).status()).toBe(204)
    await open(page, '/browse/' + key, locale, theme)
    await expect(page.getByText(t['richText.pictureGone'])).toBeVisible()
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await check()
    await button(page, t['comment.add']).click()
    await give(page, 'paste', shot(), '', t['comment.text'])
    await expect(page.getByRole('textbox', { name: t['editor.pictureText'] })).toBeVisible()
    await expect(page.getByText(t['editor.pictureNote'])).toBeVisible()
    await check()
  })
}
