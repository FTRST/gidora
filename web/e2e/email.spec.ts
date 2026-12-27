import { expect, test, type Page } from '@playwright/test'
import { checkPage, open } from './helpers'

/** This server has no mail server, so the answers about email are made up. */
async function withEmail(page: Page) {
  await page.route('**/rest/gidora/1/session', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), email: true } })
  })
  await page.route('**/rest/gidora/1/email', (route) => route.fulfill({ json: { server: 'smtp.example.com:587', from: 'Gidora <gidora@example.com>', commentText: false, signIn: 'password' } }))
}

/** Keeps the choice about comments as the server would, and returns what was sent.
 * Everyone here shares one server, so the choice is not really saved. */
async function withChoice(page: Page, server = '') {
  const settings = { server, from: server && 'Gidora <gidora@example.com>', commentText: false, signIn: server ? 'password' : 'none' }
  const sent: unknown[] = []
  await page.route('**/rest/gidora/1/email', (route) => {
    if (route.request().method() === 'GET') return route.fulfill({ json: settings })
    const body = route.request().postDataJSON()
    sent.push(body)
    settings.commentText = body.commentText
    return route.fulfill({ status: 204 })
  })
  return sent
}
const refusal = { status: 403, json: { errorMessages: ['Only server administrators can manage accounts.'], errors: {} } }

test('says that email is not set up', async ({ page }) => {
  await open(page, '/people')
  await page.getByRole('link', { name: 'Email', exact: true }).click()
  await expect(page.getByText('Email isn’t set up')).toBeVisible()
  await page.goto('/account')
  await expect(page.getByRole('heading', { name: 'Automatic watching' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Notifications by email' })).toHaveCount(0)
})

test('choose by keyboard whether emails have the text of comments, also without a mail server', async ({ page }) => {
  const sent = await withChoice(page)
  await open(page, '/people/email')
  await expect(page.getByText('Email isn’t set up')).toBeVisible()
  const edit = page.getByRole('button', { name: 'Edit settings' })
  const dialog = page.getByRole('dialog', { name: 'Email' })
  const text = dialog.getByRole('checkbox', { name: 'Put the text of comments in emails' })
  const now = page.locator('main dl').last()
  await expect(now).toContainText('Turned off')
  await edit.press('Enter')
  await expect(text).toBeFocused()
  await expect(text).not.toBeChecked()
  await expect(text).toHaveAccessibleDescription(/leaves this server by email/)
  await page.keyboard.press('Space')
  await expect(text).toBeChecked()
  await dialog.getByRole('button', { name: 'Save' }).press('Enter')
  await expect(dialog).toBeHidden()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  await expect(edit).toBeFocused()
  expect(sent).toEqual([{ commentText: true }])
  await page.reload()
  await expect(now).toContainText('Turned on')

  await edit.click()
  await text.uncheck()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  expect(sent).toEqual([{ commentText: true }, { commentText: false }])
  await page.reload()
  await expect(now).toContainText('Turned off')
})

test('a choice that could not be saved stays in the dialog, and Cancel asks first', async ({ page }) => {
  const sent = await withChoice(page, 'smtp.example.com:587')
  await open(page, '/people/email')
  await expect(page.getByText('smtp.example.com:587')).toBeVisible()
  await page.getByRole('button', { name: 'Edit settings' }).click()
  const dialog = page.getByRole('dialog', { name: 'Email' })
  const text = dialog.getByRole('checkbox', { name: 'Put the text of comments in emails' })
  const save = dialog.getByRole('button', { name: 'Save' })
  await text.check()
  await page.route('**/rest/gidora/1/email', (route) => route.fulfill(refusal), { times: 1 })
  await save.click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'This could not be saved. Try again.' })).toBeVisible()
  await expect(text).toBeChecked()
  await expect(save).toBeEnabled()
  expect(sent).toEqual([])

  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog.getByText('Discard your changes?')).toBeVisible()
  await dialog.getByRole('button', { name: 'Keep editing' }).click()
  await expect(text).toBeChecked()
  await save.click()
  await expect(page.getByText('Settings saved.')).toBeVisible()
  expect(sent).toEqual([{ commentText: true }])
  await page.getByRole('link', { name: 'GIDORA' }).click()
  await expect(page).toHaveURL('/')
})

test('the choice is only for administrators', async ({ page }) => {
  let administrator = false
  await page.route('**/rest/gidora/1/session', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), administrator } })
  })
  await open(page, '/people/email')
  await expect(page).toHaveURL('/')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Home')

  // The server refuses someone whose page still says that they are one.
  administrator = true
  await page.route('**/rest/gidora/1/email', (route) => route.fulfill(refusal))
  await page.goto('/people/email')
  await expect(page.getByRole('status').filter({ hasText: 'Something went wrong' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Edit settings' })).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the Email page fits and is accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    for (const server of ['', 'smtp.example.com:587']) {
      await withChoice(page, server)
      await open(page, '/people/email', locale, theme)
      await expect(page.locator('html')).toHaveAttribute('dir', locale === 'he' ? 'rtl' : 'ltr')
      const fits = async () => {
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
        await checkPage(page)
      }
      await page.locator('main section button').click()
      const dialog = page.getByRole('dialog')
      await dialog.getByRole('checkbox').check()
      await fits()
      await dialog.locator('button[type=submit]').click()
      await expect(dialog).toBeHidden()
      await expect(page.locator('main section [role=status]')).not.toBeEmpty()
      await fits()
    }
  })
}

test('says how Gidora signs in to the mail server', async ({ page }) => {
  await withEmail(page)
  await open(page, '/people/email')
  await expect(page.getByText('smtp.example.com:587')).toBeVisible()
  await expect(page.getByText('With a password')).toBeVisible()
})

test('send a test message and see why it failed', async ({ page }) => {
  await withEmail(page)
  let status = 502
  await page.route('**/rest/gidora/1/email/test', (route) => status === 204
    ? route.fulfill({ status })
    : route.fulfill({ status, json: { errorMessages: ['535 wrong password'], errors: {} } }))
  await open(page, '/people/email')
  await expect(page.getByText('smtp.example.com:587')).toBeVisible()
  const send = page.getByRole('button', { name: 'Send yourself a test message' })
  await send.click()
  await expect(page.getByRole('alert').filter({ hasText: '535 wrong password' })).toBeVisible()
  await checkPage(page)
  status = 204
  await send.click()
  await expect(page.getByText(/The mail server accepted the message/)).toBeVisible()
  await expect(page.getByText('535 wrong password')).toHaveCount(0)
})

test('email a password link', async ({ page }) => {
  await withEmail(page)
  let sent = ''
  await page.route('**/rest/gidora/1/email/password-link', (route) => {
    sent = route.request().postDataJSON().token
    return route.fulfill({ status: 204 })
  })
  await open(page, '/people')
  await page.getByRole('button', { name: 'Add person' }).click()
  const dialog = page.getByRole('dialog')
  const email = `mei-${crypto.randomUUID()}@example.com`
  await dialog.getByLabel('Name').fill('Mei Tanaka')
  await dialog.getByLabel('Email address').fill(email)
  await dialog.getByRole('button', { name: 'Add person' }).click()
  const link = await dialog.getByRole('textbox', { name: 'Password link' }).inputValue()
  await dialog.getByRole('button', { name: 'Send by email' }).click()
  await expect(dialog.getByText(email)).toBeVisible()
  expect(link.endsWith('#' + sent)).toBe(true)
})

test('turn emails off and on', async ({ page }) => {
  await withEmail(page)
  await open(page, '/account')
  await page.getByRole('button', { name: 'Turn off emails' }).click()
  await page.getByRole('button', { name: 'Turn on emails' }).click()
  await expect(page.getByRole('button', { name: 'Turn off emails' })).toBeVisible()
})

test('stop emails without signing in', async ({ browser, baseURL }) => {
  const page = await browser.newPage({ baseURL, storageState: { cookies: [], origins: [] } })
  await open(page, '/email/stop/wrong')
  await page.getByRole('button', { name: 'Stop these emails' }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'This link doesn’t work.' })).toBeVisible()
  await page.route('**/email-stop/*', (route) => route.fulfill({ status: 204 }))
  await page.getByRole('button', { name: 'Stop these emails' }).click()
  await expect(page.getByText('Done. You won’t get any more of these emails.')).toBeFocused()
  await page.close()
})
