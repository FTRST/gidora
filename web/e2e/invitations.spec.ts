import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { open } from './helpers'

type Handle = ReturnType<typeof createMockServer>
const call = (handle: Handle, method: string, path: string, body?: object) =>
  handle(new Request('http://localhost' + path, { method, body: body && JSON.stringify(body) }))
const settings = '/rest/gidora/1/sign-in-settings'

/** A server of its own that can send email. Without passwords, Mei is signed in
 * as an administrator: turning them off takes one who came through the provider.
 * With passwords it is Ada. */
async function serve(page: Page, passwords = false) {
  const handle = createMockServer('Example')
  if (!passwords) {
    expect((await call(handle, 'PUT', '/rest/gidora/1/people/user-mei', { administrator: true })).status).toBe(204)
    expect((await call(handle, 'GET', '/rest/gidora/1/oidc/start')).status).toBe(302)
    expect((await call(handle, 'PUT', settings, { passwords: false, accountDomains: [] })).status).toBe(204)
  }
  await page.route('**/rest/**', async (route) => {
    const req = route.request()
    const reply = await handle(new Request(req.url(), { method: req.method(), body: req.postData() }))
    await route.fulfill({ status: reply.status, headers: Object.fromEntries(reply.headers), body: await reply.text() })
  })
  return handle
}
const row = (page: Page, address: string) => page.locator('main li').filter({ hasText: address })
/** The invitations that the page asked the server to send. */
function invitations(page: Page) {
  const asked: string[] = []
  page.on('request', (r) => {
    if (r.url().endsWith('/invitation')) asked.push(`${r.method()} ${new URL(r.url()).pathname}`)
  })
  return asked
}

test('add a person while passwords are off and send the invitation, by keyboard', async ({ page }) => {
  const handle = await serve(page)
  const asked = invitations(page)
  await open(page, '/people')
  await page.getByRole('button', { name: 'Add person' }).press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill('Rin Sato')
  await dialog.getByLabel('Email address').fill('rin@example.com')
  await page.keyboard.press('Enter')
  // There is no password link. The account is all that Rin needs.
  await expect(dialog.getByText(/this person needs no password link/)).toBeFocused()
  await expect(dialog).toContainText('Rin Sato · rin@example.com')
  await expect(dialog.getByRole('textbox')).toHaveCount(0)
  expect(asked).toEqual([])

  await page.keyboard.press('Tab')
  const send = dialog.getByRole('button', { name: 'Send by email' })
  await expect(send).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(dialog.getByRole('status')).toHaveText('The mail server accepted the message to rin@example.com.')
  await expect(send).toBeFocused()
  const [rin] = await (await call(handle, 'GET', '/rest/gidora/1/people?query=rin@example.com')).json()
  expect(asked).toEqual([`POST /rest/gidora/1/people/${rin.user.accountId}/invitation`])

  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('button', { name: 'Add person' })).toBeFocused()
  await expect(row(page, 'rin@example.com').getByRole('button', { name: 'Send invitation' })).toBeVisible()
})

test('send an invitation again from the list, and see why it was not sent', async ({ page }) => {
  const handle = await serve(page)
  let refused = true
  await page.route('**/rest/gidora/1/people/*/invitation', (route) => refused
    ? route.fulfill({ status: 502, json: { errorMessages: ['550 mailbox unavailable'], errors: {} } })
    : route.fallback())
  await open(page, '/people')
  // The invitation takes the place of the password link, for people who can sign in.
  const invite = row(page, 'ada@example.com').getByRole('button', { name: 'Send invitation' })
  await expect(invite).toHaveAccessibleDescription('Ada Bello ada@example.com')
  await expect(page.getByRole('button', { name: 'Reset password' })).toHaveCount(0)
  await expect(row(page, 'sam@example.com').getByRole('button', { name: 'Reactivate' })).toBeVisible()
  await expect(row(page, 'sam@example.com').getByRole('button', { name: 'Send invitation' })).toHaveCount(0)

  await invite.press('Enter')
  const dialog = page.getByRole('dialog', { name: 'Send invitation' })
  await expect(dialog).toContainText('Ada Bello · ada@example.com')
  const send = dialog.getByRole('button', { name: 'Send by email' })
  const alert = dialog.getByRole('alert')
  await send.click()
  await expect(alert).toContainText('The message was not sent. The reason, in English:')
  await expect(alert).toContainText('550 mailbox unavailable')
  await expect(dialog.getByRole('status')).toBeEmpty()

  // Someone turned passwords on meanwhile. Then the password link is the invitation.
  refused = false
  expect((await call(handle, 'PUT', settings, { passwords: true, accountDomains: [] })).status).toBe(204)
  await send.click()
  await expect(alert).toContainText('Send a password link instead.')
  expect((await call(handle, 'PUT', settings, { passwords: false, accountDomains: [] })).status).toBe(204)
  await send.click()
  await expect(dialog.getByRole('status')).toHaveText('The mail server accepted the message to ada@example.com.')
  await expect(alert).toBeEmpty()

  // Mei is no longer an administrator, and her page doesn't know yet.
  expect((await call(handle, 'PUT', '/rest/gidora/1/people/user-mei', { administrator: false })).status).toBe(204)
  await send.click()
  await expect(alert).toContainText('Only administrators can manage accounts.')
  await expect(dialog.getByRole('status')).toBeEmpty()
  await dialog.getByRole('button', { name: 'Close' }).last().click()
  await expect(dialog).toBeHidden()
  await expect(invite).toBeFocused()
})

test('offers nothing new while email is not set up', async ({ page }) => {
  const handle = await serve(page)
  await page.route('**/rest/gidora/1/session', async (route) => {
    const reply = await call(handle, 'GET', '/rest/gidora/1/session')
    await route.fulfill({ json: { ...await reply.json(), email: false } })
  })
  const asked = invitations(page)
  await open(page, '/people')
  await page.getByRole('button', { name: 'Add person' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill('Rin Sato')
  await dialog.getByLabel('Email address').fill('rin@example.com')
  await dialog.getByRole('button', { name: 'Add person' }).click()
  // As before: the dialog closes, and the list has the person.
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('button', { name: 'Add person' })).toBeFocused()
  await expect(row(page, 'rin@example.com').getByRole('button', { name: 'Reset password' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Send invitation' })).toHaveCount(0)
  expect(asked).toEqual([])
})

test('offers a password link, not an invitation, while passwords are on', async ({ page }) => {
  await serve(page, true)
  const asked = invitations(page)
  await open(page, '/people')
  await row(page, 'mei@example.com').getByRole('button', { name: 'Reset password' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Reset password' }).click()
  await expect(dialog.getByRole('textbox', { name: 'Password link' })).toBeFocused()
  await expect(dialog.getByRole('button', { name: 'Send by email' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('button', { name: 'Send invitation' })).toHaveCount(0)
  expect(asked).toEqual([])
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`invitations fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await serve(page)
    let status = 502
    await page.route('**/rest/gidora/1/people/*/invitation', (route) => status === 204
      ? route.fulfill({ status })
      : route.fulfill({ status, json: { errorMessages: ['550 ' + 'mailbox-unavailable-'.repeat(8)], errors: {} } }))
    await open(page, '/people', locale, theme)
    await expect(page.locator('html')).toHaveAttribute('dir', locale === 'he' ? 'rtl' : 'ltr')
    const invite = page.locator('[data-invite]').first()
    await expect(invite).toBeVisible()
    await check()

    await invite.click()
    const dialog = page.locator('dialog[open]')
    const send = dialog.locator('[data-invitation] + div button')
    await send.click()
    await expect(dialog.locator('[role=alert] [lang=en]')).toBeVisible()
    await check()
    status = 204
    await send.click()
    await expect(dialog.locator('[role=status] bdi')).toBeVisible()
    await check()
  })
}
