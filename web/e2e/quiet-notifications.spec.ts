import { expect, test, type Page } from '@playwright/test'
import { checkPage, choose, newIssue, open } from './helpers'

const path = '/rest/gidora/1/email-schedule'
const projects = '/rest/gidora/1/notification-settings/project'

/** This server has no mail server, so the page is told that there is one. */
async function withEmail(page: Page) {
  await page.route('**/rest/gidora/1/session', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), email: true } })
  })
}

// Everyone here signs in as the same person, so nothing is really saved.
async function withSchedule(page: Page, saved: object) {
  const sent: unknown[] = []
  await withEmail(page)
  await page.route('**' + path, (route) => {
    if (route.request().method() === 'GET') return route.fulfill({ json: saved })
    sent.push(saved = route.request().postDataJSON())
    return route.fulfill({ status: 204 })
  })
  return sent
}

const section = (page: Page, name: string) => page.locator('section').filter({ has: page.getByRole('heading', { name, exact: true }) })

/** Opens the dialog of the section about when emails arrive. */
async function editSchedule(page: Page) {
  await section(page, 'When emails arrive').getByRole('button', { name: 'Edit settings' }).click()
  return page.getByRole('dialog', { name: 'When emails arrive' })
}

test.use({ timezoneId: 'Asia/Kolkata' })

test('choose a summary and quiet hours by keyboard', async ({ page }) => {
  const sent = await withSchedule(page, { timeZone: 'UTC' })
  await open(page, '/account')
  const form = await editSchedule(page)
  const frequency = form.getByRole('combobox', { name: 'Send emails' })
  await expect(frequency).toHaveValue('once')
  await expect(form.getByRole('combobox', { name: 'Time of the summary' })).toHaveCount(0)

  await expect(frequency).toBeFocused()
  await page.keyboard.press('o') // "Once a day"
  await expect(frequency).toHaveValue('daily')
  await page.keyboard.press('Tab')
  const time = form.getByRole('combobox', { name: 'Time of the summary' })
  await expect(time).toBeFocused()
  await page.keyboard.press('ArrowDown')
  await expect(time).toHaveValue('08:30')
  await page.keyboard.press('Tab')
  await expect(form.getByRole('checkbox', { name: 'Quiet hours' })).toBeFocused()
  await page.keyboard.press('Space')
  await expect(form.getByText('On the next day')).toBeVisible()
  await form.getByRole('checkbox', { name: 'Saturday' }).press('Space')
  await form.getByRole('checkbox', { name: 'Sunday' }).press('Space')

  // The browser's zone is only a suggestion.
  const zone = form.getByRole('combobox', { name: 'Time zone' })
  await expect(zone).toHaveValue('UTC')
  const suggestion = form.getByRole('button', { name: 'Use this browser’s time zone' })
  await suggestion.press('Enter')
  await expect(suggestion).toHaveCount(0)
  await expect(zone).toBeFocused()

  await form.getByRole('button', { name: 'Save' }).press('Enter')
  await expect(form).toBeHidden()
  const now = section(page, 'When emails arrive')
  await expect(now.getByText('Settings saved.')).toBeVisible()
  await expect(now.getByRole('button', { name: 'Edit settings' })).toBeFocused()
  const browser = await page.evaluate(() => Intl.DateTimeFormat().resolvedOptions().timeZone)
  expect(sent).toEqual([{
    timeZone: browser, daily: '08:30',
    quiet: { from: '20:00', to: '08:00', days: ['monday', 'tuesday', 'wednesday', 'thursday', 'friday'] },
  }])
  await page.reload()
  await expect(now.locator('dl')).toContainText(/Once a day.*Turned on.*Monday.*Friday/)
  await editSchedule(page)
  await expect(time).toHaveValue('08:30')
  await expect(form.getByRole('checkbox', { name: 'Friday' })).toBeChecked()
  await expect(form.getByRole('checkbox', { name: 'Sunday' })).not.toBeChecked()
})

test('say what is wrong with quiet hours and the zone', async ({ page }) => {
  const sent = await withSchedule(page, { timeZone: 'UTC', quiet: { from: '20:00', to: '08:00', days: ['monday'] } })
  await open(page, '/account')
  const form = await editSchedule(page)
  const save = form.getByRole('button', { name: 'Save' })
  const until = form.getByRole('combobox', { name: 'Quiet until' })
  await until.selectOption('20:00')
  await save.click()
  await expect(form.getByText('Choose an end that differs from the start.')).toBeVisible()
  await expect(until).toBeFocused()
  await until.selectOption('21:00')
  await form.getByRole('checkbox', { name: 'Monday' }).uncheck()
  await save.click()
  await expect(form.getByText('Choose at least one day.')).toBeVisible()
  await expect(form.getByRole('checkbox', { name: 'Monday' })).toBeFocused()
  expect(sent).toEqual([])
  await form.getByRole('checkbox', { name: 'Tuesday' }).check()
  await page.route('**' + path, (route) => route.fulfill({ status: 400, json: { errorMessages: [], errors: { timeZone: 'No.' } } }))
  await save.click()
  await expect(form.getByText('The server doesn’t know this time zone.')).toBeVisible()
  await expect(form.getByRole('combobox', { name: 'Time zone' })).toBeFocused()
})

test('choose something else for a project', async ({ page, request }) => {
  const key = (await newIssue(request)).split('-')[0]!
  await open(page, '/account')
  const list = section(page, 'Single projects')
  await list.getByRole('button', { name: 'Choose for a project' }).click()
  const dialog = page.getByRole('dialog', { name: 'Notifications for a project' })
  await expect(dialog.getByRole('combobox', { name: 'Project', exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByText('Choose a project.')).toBeVisible()
  await choose(dialog.getByRole('combobox', { name: 'Project', exact: true }), `Demo shop (${key})`)
  const status = dialog.getByRole('combobox', { name: 'An issue changes its status' })
  await expect(status).toHaveValue('general')
  await status.selectOption({ label: 'Not at all' })
  await dialog.getByRole('button', { name: 'Save' }).press('Enter')
  await expect(dialog).toBeHidden()
  const item = list.getByRole('listitem').filter({ hasText: key })
  await expect(item).toContainText('An issue changes its status: Not at all')
  const mine = async () => ((await (await request.get(projects)).json()) as { key: string; choices: object }[]).find((p) => p.key === key)?.choices
  expect(await mine()).toEqual({ assignment: 'general', mention: 'general', status: 'none', comment: 'general', update: 'general', message: 'general', rule: 'general' })

  await item.getByRole('button', { name: /^Change/ }).click()
  await expect(status).toHaveValue('none')
  await status.selectOption({ label: 'Use the general setting' })
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(item).toHaveCount(0)
  await expect(page.getByRole('heading', { name: 'Single projects' })).toBeFocused()
  expect(await mine()).toBeUndefined()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the times fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    await withSchedule(page, { timeZone: 'America/Argentina/ComodRivadavia', daily: '08:00', quiet: { from: '20:00', to: '20:00', days: ['monday'] } })
    await page.route('**' + projects, (route) => route.fulfill({ json: [
      { id: '10000', key: 'DEMO', name: 'Donaudampfschifffahrtsgesellschaft', choices: { assignment: 'app', mention: 'general', status: 'none', comment: 'all', update: 'general', message: 'general', rule: 'general' } },
    ] }))
    await open(page, '/account', locale, theme)
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await expect(page.locator('main li').filter({ hasText: 'DEMO' })).toBeVisible()
    await check()
    await page.locator('[aria-describedby=email-schedule-title]').click()
    const quiet = page.locator('dialog[open]')
    await quiet.locator('button[type=submit]').click()
    await expect(quiet.locator('[aria-invalid=true]')).toBeFocused()
    await check()
    await page.keyboard.press('Escape')
    await expect(quiet).toHaveCount(0)
    await page.locator('main li').filter({ hasText: 'DEMO' }).getByRole('button').click()
    await expect(page.locator('dialog[open] select')).toHaveCount(7)
    await check()
  })
}
