import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const file = (name: string) => ({ name, mimeType: 'text/plain', buffer: Buffer.from('abc') })
const dialog = (page: Page) => page.getByRole('dialog')
const button = (page: Page, name: string) => dialog(page).getByRole('button', { name, exact: true })
const input = (page: Page) => dialog(page).locator('input[type=file]')

async function start(page: Page, locale: 'en' | 'de' | 'he' = 'en', theme = 'light') {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key, locale, theme)
  await page.getByRole('heading', { name: 'It breaks' }).waitFor()
  await page.locator('header').getByRole('button', { name: { en: 'Create issue', de: 'Vorgang erstellen', he: 'יצירת משימה' }[locale] }).press('Enter')
  await input(page).waitFor({ state: 'attached' })
  return key.replace('-1', '-2')
}

test('choose, remove and create with two files by keyboard', async ({ page }) => {
  const key = await start(page)
  await dialog(page).getByLabel('Summary').pressSequentially('Steps')
  const chooser = page.waitForEvent('filechooser')
  await button(page, 'Add files').press('Enter')
  await (await chooser).setFiles([file('one.txt'), file('two.txt'), file('extra.txt')])
  await expect(dialog(page).getByText('one.txt').locator('..')).toContainText(/3\s*(byte|B)/)
  await button(page, 'Remove extra.txt').press('Enter')
  await expect(button(page, 'Add files')).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(button(page, 'Cancel')).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(button(page, 'Create')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL('/browse/' + key)
  const files = page.getByRole('region', { name: 'Files' })
  await expect(files.getByRole('link', { name: 'one.txt' })).toBeVisible()
  await expect(files.getByRole('link', { name: 'two.txt' })).toBeVisible()
  await expect(files.getByRole('listitem')).toHaveCount(2)
})

test('warn while uploading, continue after failure and retry only the missing file', async ({ page }) => {
  const key = await start(page)
  let creates = 0
  page.on('request', r => {
    if (r.method() === 'POST' && r.url().endsWith('/rest/api/3/issue')) creates++
  })
  let release = () => {}
  const held = new Promise<void>(resolve => { release = resolve })
  const first = page.waitForRequest('**/attachments')
  let uploads = 0
  let concurrent = false
  await page.route('**/attachments', async route => {
    if (++uploads !== 1) return route.continue()
    await held
    concurrent = uploads > 1
    await route.fulfill({ status: 403, json: { errors: {} } })
  })
  await dialog(page).getByLabel('Summary').fill('Retry')
  await input(page).setInputFiles([file('missing.txt'), file('saved.txt')])
  await button(page, 'Create').click()
  await first
  await expect(dialog(page).getByRole('status')).toContainText('missing.txt')
  await page.keyboard.press('Escape')
  await expect(button(page, 'Keep editing')).toBeVisible()
  release()
  await expect(button(page, 'Keep editing')).toHaveCount(0)
  await expect(page.getByRole('dialog', { name: 'Issue created' })).toBeVisible()
  await expect(dialog(page).getByRole('link', { name: key })).toHaveAttribute('href', '/browse/' + key)
  await expect(dialog(page).getByRole('alert')).toContainText('missing.txt')
  await expect(dialog(page)).not.toContainText('saved.txt')
  await expect(button(page, 'Create')).toHaveCount(0)
  await button(page, 'Try again').press('Enter')
  await expect(page).toHaveURL('/browse/' + key)
  expect(creates).toBe(1)
  expect(uploads).toBe(3)
  expect(concurrent).toBe(false)
  for (const name of ['missing.txt', 'saved.txt']) await expect(page.getByRole('link', { name })).toHaveCount(1)
})

test('finish after failure without a discard prompt', async ({ page }) => {
  const key = await start(page)
  await page.route('**/attachments', route => route.abort())
  await dialog(page).getByLabel('Summary').fill('Finish')
  await input(page).setInputFiles(file('failed.txt'))
  await button(page, 'Create').click()
  await button(page, 'Finish').click()
  await expect(page).toHaveURL('/browse/' + key)
  await expect(dialog(page)).toHaveCount(0)
})

test('retry a settings failure and hide the picker if uploads are disabled', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key)
  await page.getByRole('heading', { name: 'It breaks' }).waitFor()
  await page.route('**/attachment/meta', route => route.abort())
  await page.getByRole('button', { name: 'Create issue' }).click()
  await expect(dialog(page).getByText(/load the file size limit/)).toBeVisible()
  await page.route('**/attachment/meta', route => route.fulfill({ json: { enabled: false, uploadLimit: 100 } }))
  await button(page, 'Try again').click()
  await expect(dialog(page).getByRole('region', { name: 'Files' })).toHaveCount(0)
  await expect(input(page)).toHaveCount(0)
  await dialog(page).getByLabel('Summary').fill('Without files')
  await button(page, 'Create').click()
  await expect(page).toHaveURL('/browse/' + key.replace('-1', '-2'))
})

test('reject large and excess files across picks and warn on unsaved files alone', async ({ page }) => {
  await page.route('**/attachment/meta', route => route.fulfill({ json: { enabled: true, uploadLimit: 3 } }))
  await start(page)
  await input(page).setInputFiles([file('ok.txt'), { ...file('large.txt'), buffer: Buffer.alloc(4) }])
  await expect(dialog(page).getByText(/large.txt.*is larger/)).toBeVisible()
  await input(page).setInputFiles(Array.from({ length: 20 }, (_, n) => file(n + '.txt')))
  await expect(dialog(page).getByRole('region', { name: 'Files' }).getByRole('listitem')).toHaveCount(20)
  await expect(dialog(page).getByText(/19.txt.*20/)).toBeVisible()
  await page.keyboard.press('Escape')
  await button(page, 'Discard').click()
  await expect(dialog(page)).toBeHidden()
  await page.getByRole('button', { name: 'Create issue' }).press('Enter')
  await expect(button(page, 'Add files')).toBeVisible()
  await expect(dialog(page).getByText('ok.txt')).toHaveCount(0)
})

test('keep files but block creation in a project without upload permission', async ({ page }) => {
  const other = await newIssue(page.request)
  await start(page)
  const project = dialog(page).getByLabel('Project')
  const first = await project.inputValue()
  await input(page).setInputFiles(file('kept.txt'))
  await dialog(page).getByLabel('Summary').fill('Switch')
  await page.route('**/mypermissions*', route => route.fulfill({ json: { permissions: {
    ASSIGN_ISSUES: { havePermission: true }, CREATE_ATTACHMENTS: { havePermission: false },
  } } }))
  await project.selectOption({ label: 'Demo shop (' + other.split('-')[0] + ')' })
  await expect(dialog(page).getByText(/Remove the files/)).toBeVisible()
  await expect(input(page)).toHaveCount(0)
  await button(page, 'Create').click()
  await expect(button(page, 'Remove kept.txt')).toBeVisible()
  await page.unroute('**/mypermissions*')
  await project.selectOption(first)
  await expect(button(page, 'Add files')).toBeVisible()
  await expect(button(page, 'Remove kept.txt')).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`chosen files fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    await start(page, locale, theme)
    await page.setViewportSize({ width: 320, height: 640 })
    const name = 'a'.repeat(120) + '.txt'
    await input(page).setInputFiles([file(name), file('צילום.txt')])
    await expect(dialog(page).getByText(name)).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect(await dialog(page).evaluate(d => [...d.querySelectorAll('div'), d].filter(e => e === d || getComputedStyle(e).overflowY === 'auto').every(e => e.scrollWidth <= e.clientWidth))).toBe(true)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
