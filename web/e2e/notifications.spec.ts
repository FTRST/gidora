import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import type { Schemas } from '../src/api/client'
import { doc, newIssue, open, paragraph } from './helpers'

const path = '/rest/gidora/1/notifications'
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const bell = (page: Page) => page.getByRole('link', { name: /Notifications/ })
const event = (id: string, issueKey = 'DEMO-1'): Schemas['GidoraNotification'] => ({
  id, issueKey, summary: 'A long discussion', kind: 'assignment', read: false,
  actor: { accountId: 'mei', displayName: 'Mei Tanaka' }, created: '2026-12-26T10:00:00Z',
})

// The browser tests share one account. Keep its real notifications untouched.
async function inbox(page: Page, rows: Schemas['GidoraNotification'][]) {
  const writes: unknown[] = []
  await page.route((url) => url.pathname === path || url.pathname.startsWith(path + '/'), async (route) => {
    const request = route.request()
    const { pathname, searchParams } = new URL(request.url())
    const unread = rows.filter((row) => !row.read)
    if (pathname === path + '/count') return route.fulfill({ json: { count: Math.min(100, unread.length) } })
    if (pathname === path) {
      const all = searchParams.get('unread') === 'true' ? unread : rows
      const start = searchParams.has('cursor') ? all.findIndex((row) => row.id === searchParams.get('cursor')) + 1 : 0
      const values = all.slice(start, start + Math.min(2, Number(searchParams.get('maxResults') ?? 2)))
      const nextCursor = start + values.length < all.length ? values.at(-1)?.id : undefined
      return route.fulfill({ json: { values, nextCursor } })
    }
    const body = request.postDataJSON()
    writes.push([request.method(), pathname.slice(path.length + 1), body])
    if (body.through) {
      for (const row of rows.slice(rows.findIndex((row) => row.id === body.through))) row.read = true
    } else rows.find((row) => pathname === path + '/' + row.id)!.read = body.read
    return route.fulfill({ status: 204 })
  })
  return writes
}

async function visibility(page: Page, hidden: boolean) {
  await page.evaluate((hidden) => {
    Object.defineProperty(document, 'hidden', { configurable: true, value: hidden })
    document.dispatchEvent(new Event('visibilitychange'))
  }, hidden)
}

test('unread runs span pages, stop at read rows and open the comment', async ({ page }) => {
  const key = await newIssue(page.request)
  const comment = await page.request.post(`/rest/api/3/issue/${key}/comment`, { data: { body: doc(paragraph('Here')) } })
  const commentId = (await comment.json()).id
  const writes = await inbox(page, [
    { ...event('5', key), read: true },
    { ...event('4', key), kind: 'comment', commentId },
    { ...event('3', key), kind: 'status', fromStatus: 'To Do', toStatus: 'Done' },
    event('2', 'OTHER-1'),
  ])
  await open(page, '/')
  await expect(bell(page)).toHaveAccessibleName('Notifications, 3 unread')
  await bell(page).click()
  const links = page.getByRole('main').getByRole('link')
  await expect(links).toHaveCount(2)
  await button(page, 'Show more').click()
  await expect(links).toHaveCount(3)
  await expect(page.getByRole('main')).toContainText('Mei Tanaka changed the status from To Do to Done')
  await links.nth(1).click()
  await expect(page).toHaveURL(new RegExp(`/browse/${key}#comment-${commentId}$`))
  const target = page.locator(`#comment-${commentId}`)
  await expect(target).toBeInViewport()
  // What loads later must not push it away, but the person can still scroll.
  await page.locator('h1').evaluate((title) => { title.style.marginBottom = '3000px' })
  await expect(target).toBeInViewport()
  await page.keyboard.press('Home')
  await page.locator('h1').evaluate((title) => { title.style.marginBottom = '4000px' })
  await expect(target).not.toBeInViewport()
  await expect(bell(page)).toHaveAccessibleName('Notifications, 1 unread')
  expect(writes).toEqual([['PUT', '4', { read: true }], ['PUT', '3', { read: true }]])
})

test('marking through the displayed event leaves a new arrival unread', async ({ page }) => {
  const rows = [event('2'), { ...event('1'), read: true }]
  const writes = await inbox(page, rows)
  await open(page, '/notifications')
  await button(page, 'Mark as read').click()
  await expect(bell(page)).toHaveAccessibleName('Notifications, 0 unread')
  await button(page, 'Mark as unread').last().click()
  await expect(bell(page)).toHaveAccessibleName('Notifications, 1 unread')
  await button(page, 'Show only unread').click()
  await expect(page).toHaveURL(/notifications\?unread=true$/)
  await expect(page.getByRole('main').getByRole('link')).toHaveCount(1)
  rows.unshift(event('3', 'NEW-1'))
  await visibility(page, false)
  await expect(button(page, 'Show new notifications')).toBeVisible()
  await expect(page.getByText('NEW-1')).toHaveCount(0)
  await expect(bell(page)).toHaveAccessibleName('Notifications, 2 unread')
  await button(page, 'Mark all as read').click()
  await expect(bell(page)).toHaveAccessibleName('Notifications, 1 unread')
  expect(writes.at(-1)).toEqual(['POST', 'read', { through: '1' }])
  await button(page, 'Show new notifications').click()
  await expect(page.getByText('NEW-1')).toBeVisible()
  await button(page, 'Mark as read').click()
  await expect(page.getByText('No unread notifications')).toBeVisible()
})

test('a read in another tab can offset a new notification', async ({ page }) => {
  const rows = [event('1')]
  await inbox(page, rows)
  await open(page, '/notifications')
  await expect(page.getByText('DEMO-1')).toBeVisible()
  await expect(bell(page)).toHaveAccessibleName('Notifications, 1 unread')
  rows[0]!.read = true
  rows.unshift(event('2', 'NEW-1'))
  await visibility(page, false)
  await expect(button(page, 'Show new notifications')).toBeVisible()
  await expect(page.getByText('NEW-1')).toHaveCount(0)
})

test('a failed load offers a retry and a missing event clears stale details', async ({ page }) => {
  await inbox(page, [event('1')])
  await page.route((url) => url.pathname === path, (route) => route.fulfill({ status: 500 }), { times: 1 })
  await page.route('**' + path + '/1', (route) => route.fulfill({ status: 404 }))
  await open(page, '/notifications')
  await button(page, 'Try again').click()
  await button(page, 'Mark as read').click()
  await expect(page.getByText('Notification unavailable')).toBeVisible()
  await expect(page.getByText('DEMO-1')).toHaveCount(0)
})

test('a link opens its issue even if marking fails', async ({ page }) => {
  await inbox(page, [event('1')])
  await page.route('**' + path + '/1', (route) => route.fulfill({ status: 500 }))
  await open(page, '/notifications')
  await page.getByRole('main').getByRole('link').click()
  await expect(page).toHaveURL(/\/browse\/DEMO-1$/)
})

test('a visible tab checks each minute, a hidden tab waits until it returns', async ({ page }) => {
  await page.clock.install()
  // Without a stream. live-notifications.spec.ts tests the stream.
  await page.route('**/rest/gidora/1/news', (route) => route.fulfill({ status: 503 }))
  let calls = 0
  await page.route('**' + path + '/count', (route) => route.fulfill({ json: { count: ++calls } }))
  await open(page, '/')
  await expect(bell(page)).toHaveAccessibleName('Notifications, 1 unread')
  await page.clock.fastForward(60000)
  await expect(bell(page)).toHaveAccessibleName('Notifications, 2 unread')
  await visibility(page, true)
  await page.clock.fastForward(180000)
  await visibility(page, false)
  await expect(bell(page)).toHaveAccessibleName('Notifications, 3 unread')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`notifications fit and pass accessibility checks in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const rows = Array.from({ length: 100 }, (_, i) => event(String(100 - i)))
    rows[0]!.summary = 'א'.repeat(120)
    await inbox(page, rows)
    await open(page, '/notifications', locale, theme)
    await expect(page.getByText('99+', { exact: true })).toBeVisible()
    await expect(page.getByText('DEMO-1')).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    rows.unshift(event('101', 'NEW-1'))
    await visibility(page, false)
    const showNew = { en: 'Show new notifications', de: 'Neue Benachrichtigungen anzeigen', he: 'הצגת התראות חדשות' }
    await expect(button(page, showNew[locale])).toBeVisible()
    await expect(page.getByText('NEW-1')).toHaveCount(0)
  })
}
