import { expect, test, type Page } from '@playwright/test'
import { checkPage, open } from './helpers'

const devices = '/rest/gidora/1/devices'
const settings = '/rest/gidora/1/device-settings'
const key = 'BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4'
const phone = { id: '1', name: 'Firefox, Android', created: '2026-12-20T10:00:00Z', current: false }

/** A headless browser has no push service and refuses notifications. So both are
 * made up, and also the answers, because the setting is for the whole server.
 * The service worker is the real one. */
async function withDevices(page: Page, list = [phone], permission = 'default') {
  const sent: unknown[] = []
  await page.route('**/rest/gidora/1/session', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), push: true } })
  })
  await page.route('**' + devices, (route) => {
    if (route.request().method() === 'GET') return route.fulfill({ json: { key, devices: list } })
    const body = route.request().postDataJSON()
    sent.push(body)
    list = [{ ...phone, id: '2', name: body.name, current: true }, ...list.filter((d) => !d.current)]
    return route.fulfill({ status: 204 })
  })
  await page.route('**' + devices + '/*', (route) => {
    const id = route.request().url().split('/').at(-1)
    sent.push(id)
    list = list.filter((d) => d.id !== id)
    return route.fulfill({ status: 204 })
  })
  await page.addInitScript((permission) => {
    const asked = { times: 0, subscribed: false }
    Object.assign(window, { asked })
    Object.defineProperty(Notification, 'permission', { configurable: true, get: () => permission })
    Notification.requestPermission = async () => {
      asked.times++
      if (permission === 'default') permission = 'granted'
      return permission as NotificationPermission
    }
    const subscription = {
      toJSON: () => ({ endpoint: 'https://push.example.net/1', keys: { p256dh: 'key', auth: 'secret' } }),
      unsubscribe: async () => {
        asked.subscribed = false
        return true
      },
    } as unknown as PushSubscription
    PushManager.prototype.getSubscription = async () => asked.subscribed ? subscription : null
    PushManager.prototype.subscribe = async () => {
      asked.subscribed = true
      return subscription
    }
  }, permission)
  return sent
}

const asked = (page: Page) => page.evaluate(() => (window as unknown as { asked: { times: number; subscribed: boolean } }).asked)
const section = (page: Page) => page.locator('section').filter({ has: page.getByRole('heading', { name: 'Alerts on devices' }) })

test('turn this browser on and off, only by a button', async ({ page }) => {
  const sent = await withDevices(page)
  await open(page, '/account')
  const list = section(page)
  await expect(list.getByRole('listitem')).toHaveCount(1)
  expect(await asked(page)).toEqual({ times: 0, subscribed: false })
  await list.getByRole('button', { name: 'Turn on in this browser' }).click()
  await expect(list.getByRole('listitem')).toHaveCount(2)
  await expect(list.getByText('This browser')).toBeVisible()
  await expect(list.getByRole('heading')).toBeFocused()
  expect(await asked(page)).toEqual({ times: 1, subscribed: true })
  expect(sent).toEqual([{ endpoint: 'https://push.example.net/1', p256dh: 'key', auth: 'secret', name: expect.stringContaining('Chrome') }])

  await list.getByRole('listitem').filter({ hasText: 'This browser' }).getByRole('button', { name: 'Remove' }).click()
  await expect(list.getByRole('listitem')).toHaveCount(1)
  await expect.poll(async () => (await asked(page)).subscribed).toBe(false)
  await list.getByRole('button', { name: 'Remove' }).click()
  await expect(list.getByText('No devices yet')).toBeVisible()
  expect(sent.slice(1)).toEqual(['2', '1'])
  // The choices speak of devices too, but this server has no email.
  await page.getByRole('button', { name: 'Edit settings' }).first().click()
  await expect(page.getByRole('combobox', { name: 'Someone mentions you' }).getByRole('option')).toHaveText(['In the app and on devices', 'Only in the app', 'Not at all'])
  await page.keyboard.press('Escape')
  await expect(page.getByRole('heading', { name: 'Quiet hours' })).toBeVisible()
  await page.getByRole('button', { name: 'Edit settings' }).last().click()
  await expect(page.getByRole('checkbox', { name: 'Quiet hours' })).toBeVisible()
  await expect(page.getByRole('combobox', { name: 'Send emails' })).toHaveCount(0)
})

test('say when the browser blocks alerts', async ({ page }) => {
  await withDevices(page, [], 'denied')
  await open(page, '/account')
  await expect(section(page).getByText(/This browser blocks notifications/)).toBeVisible()
  await expect(section(page).getByRole('button', { name: 'Turn on in this browser' })).toHaveCount(0)
})

test('someone else in this browser starts without alerts', async ({ page }) => {
  const sent = await withDevices(page, [])
  await page.addInitScript(() => localStorage.setItem('gidora.device', JSON.stringify({ account: 'someone', renew: true })))
  await open(page, '/account')
  await expect.poll(() => page.evaluate(() => localStorage.getItem('gidora.device'))).toBeNull()
  expect(sent).toEqual([])
})

test('an administrator turns alerts on for the server', async ({ page }) => {
  let enabled = false
  await page.route('**' + settings, (route) => {
    if (route.request().method() === 'GET') return route.fulfill({ json: { enabled } })
    enabled = route.request().postDataJSON().enabled
    return route.fulfill({ status: 204 })
  })
  await open(page, '/people')
  await page.getByRole('link', { name: 'Alerts on devices' }).click()
  await expect(page.getByText(/through a service of the browser’s maker/)).toBeVisible()
  await page.getByRole('button', { name: 'Turn on alerts' }).click()
  await expect(page.getByText('Alerts are turned on for this server.')).toBeVisible()
  expect(enabled).toBe(true)
  await page.getByRole('button', { name: 'Turn off alerts' }).click()
  await expect(page.getByText('Alerts are turned off for this server.')).toBeVisible()
  expect(enabled).toBe(false)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`devices fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    await withDevices(page, [{ ...phone, current: true }, { ...phone, id: '2', name: 'Donaudampfschifffahrtsgesellschaft'.repeat(2) }])
    await page.route('**' + settings, (route) => route.fulfill({ json: { enabled: false } }))
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await open(page, '/account', locale, theme)
    await expect(page.locator('[id^=device-]')).toHaveCount(2)
    await check()
    await page.goto('/people/device-alerts')
    await expect(page.locator('main p')).not.toHaveCount(0)
    await page.locator('main button').waitFor()
    await check()
  })
}
