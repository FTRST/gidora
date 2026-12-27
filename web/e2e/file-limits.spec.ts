import { expect, test, type Browser, type Page } from '@playwright/test'
import { checkPage, newIssue, open } from './helpers'

const MiB = 2 ** 20
const all = '/rest/gidora/1/files'
const own = (key: string) => `/rest/gidora/1/project/${key}/files`
const steps = { name: 'steps.txt', mimeType: 'text/plain', buffer: Buffer.from('Press the button.') }
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAGAAAABACAIAAABqVuVZAAAAi0lEQVR42u3XIRXAMAxF0eKxgrJZmbEKrZIKmIOhgH/W+04UXJKkbX3WEAACBAgQIEDHAa1xxw4gQIAAAQIECJBDERAgQIAAARKgeqB+WIAAAcoCEiBAgAABcklnLm9AgAClAwkQIECAAAECBCivaz7lAwgQIECAAAECBAjQ/4G8GoAAAQIkQIAKegHuekooqwyJmwAAAABJRU5ErkJggg==', 'base64')

const row = (page: Page, key: string) => page.locator('main').getByRole('listitem').filter({ hasText: key })
const limit = (page: Page, key: string) => row(page, key).getByRole('button', { name: 'Change limit' })
/** The answer to a limit that the page saves: the default, or with `project` the one of a project. */
const saved = (page: Page, project = false) => page.waitForResponse((r) =>
  r.request().method() === 'PUT' && (project ? /^\/rest\/gidora\/1\/project\/[^/]+\/files$/ : /^\/rest\/gidora\/1\/files$/).test(new URL(r.url()).pathname))

/** Adds an issue in a project of its own, with a limit in bytes for its files. */
async function limited(page: Page, bytes: number | null) {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  expect((await page.request.put(own(key), { data: { limit: bytes } })).status()).toBe(204)
  return { issue, key }
}
const addFile = async (page: Page, issue: string) =>
  expect((await page.request.post(`/rest/api/3/issue/${issue}/attachments`, { multipart: { file: { ...steps, buffer: Buffer.from('abc') } } })).status()).toBe(200)

/** Signs a new person in, in a window of their own, with this role in the project. */
async function person(browser: Browser, baseURL: string, admin: Page, name: string, key: string, role: string) {
  const email = crypto.randomUUID() + '@example.com'
  const password = crypto.randomUUID()
  const made = await admin.request.post('/rest/gidora/1/people', { data: { name, email, administrator: false } })
  expect(made.status()).toBe(200)
  const { token } = await made.json()
  const page = await browser.newPage({ baseURL, storageState: { cookies: [], origins: [] } })
  expect((await page.request.post('/rest/gidora/1/password', { data: { token, password } })).status()).toBe(204)
  expect((await page.request.post('/rest/gidora/1/session', { data: { email, password } })).status()).toBe(200)
  const { accountId } = await (await page.request.get('/rest/api/3/myself')).json()
  expect((await admin.request.put(`/rest/gidora/1/project/${key}/member/${accountId}?role=${role}`)).status()).toBe(204)
  return page
}

test('an administrator sets the default limit and removes it again, by keyboard', async ({ page }) => {
  expect((await page.request.put(all, { data: { limit: null } })).status()).toBe(204)
  await open(page, '/projects')
  await page.getByRole('link', { name: 'Limits for files' }).click()
  await expect(page).toHaveURL('/file-limits')
  await expect(page).toHaveTitle('Limits for files · Gidora')
  const top = page.locator('main section').filter({ has: page.getByRole('heading', { name: 'Default limit' }) })
  const change = top.getByRole('button', { name: 'Change limit' })
  const dialog = page.getByRole('dialog', { name: 'Change limit' })
  await expect(change).toHaveAccessibleDescription('Default limit')
  await expect(top).toContainText('No limit')
  await change.press('Enter')
  const field = dialog.getByLabel('Default limit')
  await expect(field).toBeFocused()
  await expect(field).toHaveAccessibleDescription(/Leave the field empty for no limit/)
  await field.fill('2.5')
  await page.keyboard.press('Enter')
  await expect(field).toHaveAccessibleDescription(/Enter a whole number of MiB/)
  await expect(field).toBeFocused()

  // Far more than the files of any other test use, which this limits too.
  let answer = saved(page)
  await field.fill('1048576')
  await page.keyboard.press('Enter')
  expect((await answer).status()).toBe(204)
  expect((await answer).request().postDataJSON()).toEqual({ limit: 1048576 * MiB })
  await expect(dialog).toBeHidden()
  await expect(change).toBeFocused()
  await expect(top).toContainText('1,024 GB')

  // Escape asks before it gives a change up.
  await page.keyboard.press('Enter')
  await expect(field).toHaveValue('1048576')
  await field.fill('7')
  await page.keyboard.press('Escape')
  await dialog.getByRole('button', { name: 'Discard' }).press('Enter')
  await expect(dialog).toBeHidden()
  await expect(change).toBeFocused()
  await expect(top).toContainText('1,024 GB')

  await page.keyboard.press('Enter')
  answer = saved(page)
  await field.fill('')
  await page.keyboard.press('Enter')
  expect((await answer).status()).toBe(204)
  expect((await answer).request().postDataJSON()).toEqual({ limit: null })
  await expect(dialog).toBeHidden()
  await expect(change).toBeFocused()
  await expect(top).toContainText('No limit')
})

test('a project gets its own limit, fills up, and gets the default back', async ({ page }) => {
  const { issue, key } = await limited(page, null)
  await addFile(page, issue)
  await open(page, '/file-limits')
  const item = row(page, key)
  const dialog = page.getByRole('dialog')
  const field = dialog.getByLabel(`Limit for ${key}`)
  const save = dialog.getByRole('button', { name: 'Save' })
  await expect(item).toContainText(/Used: .?3\s*(byte|B)/)
  await expect(item).toContainText('the default')
  await expect(item).not.toContainText('No room left')

  await limit(page, key).click()
  await expect(field).toBeFocused()
  await expect(field).toHaveValue('')
  await expect(field).toHaveAccessibleDescription(/Leave the field empty to use the default limit/)
  let answer = saved(page, true)
  await field.fill('1')
  await save.click()
  expect((await answer).request().postDataJSON()).toEqual({ limit: MiB })
  await expect(dialog).toBeHidden()
  await expect(limit(page, key)).toBeFocused()
  await expect(item).toContainText(/1 MB.*its own limit/)
  await expect(item).not.toContainText('No room left')
  expect(await (await page.request.get(own(key))).json()).toEqual({ used: 3, limit: MiB, own: true })

  // With 0 nothing fits, and the page says so in words.
  await limit(page, key).click()
  await expect(field).toHaveValue('1')
  answer = saved(page, true)
  await field.fill('0')
  await page.keyboard.press('Enter')
  expect((await answer).request().postDataJSON()).toEqual({ limit: 0 })
  await expect(item).toContainText('No room left. Nobody can add files to this project.')
  await expect(item).toContainText(/Limit: .?0\s*(byte|B).*its own limit/)

  await expect(dialog).toBeHidden()
  await limit(page, key).click()
  answer = saved(page, true)
  await field.fill('')
  await save.click()
  expect((await answer).request().postDataJSON()).toEqual({ limit: null })
  await expect(item).toContainText('the default')
  await expect(item).not.toContainText('No room left')
  expect(await (await page.request.get(own(key))).json()).toMatchObject({ used: 3, own: false })
})

test('a project in the trash is listed, and nothing changes its limit', async ({ page }) => {
  const { key } = await limited(page, 5 * MiB)
  await open(page, '/file-limits')
  const item = row(page, key)
  await expect(item).toContainText(/5 MB.*its own limit/)
  await expect(item).not.toContainText('In the trash')

  // It goes to the trash while the page is open.
  expect((await page.request.delete(`/rest/api/3/project/${key}`)).status()).toBe(204)
  await limit(page, key).click()
  const field = page.getByRole('dialog').getByLabel(`Limit for ${key}`)
  await expect(field).toHaveValue('5')
  await field.fill('6')
  await page.keyboard.press('Enter')
  await expect(field).toHaveAccessibleDescription(/This project isn’t there any more/)
  await expect(field).toBeFocused()

  await page.reload()
  await expect(item).toContainText('In the trash')
  await expect(item).toContainText(/5 MB.*its own limit/)
  await expect(item.getByRole('button')).toHaveCount(0)
})

test('people who manage a project read what its files use, and nobody else does', async ({ page, browser, baseURL }) => {
  const { issue, key } = await limited(page, 5 * MiB)
  await addFile(page, issue)
  const files = (who: Page) => who.locator('main section').filter({ has: who.getByRole('heading', { name: 'Files', exact: true }) })

  const manager = await person(browser, baseURL!, page, 'Mei Tanaka', key, 'Administrator')
  await open(manager, `/projects/${key}`)
  await expect(files(manager)).toContainText(/Used: .?3\s*(byte|B)/)
  await expect(files(manager)).toContainText(/Limit: .?5 MB.*its own limit/)
  await expect(files(manager).getByRole('button')).toHaveCount(0)
  await expect(files(manager).getByRole('link')).toHaveCount(0)

  // Managing a project doesn't open the page of the server administrators.
  await manager.goto('/projects')
  await expect(row(manager, key)).toBeVisible()
  await expect(manager.getByRole('link', { name: 'Limits for files' })).toHaveCount(0)
  await manager.goto('/file-limits')
  await expect(manager).toHaveURL('/')
  expect((await manager.request.get(all)).status()).toBe(403)

  const member = await person(browser, baseURL!, page, 'Noam Levy', key, 'Member')
  const allowed = member.waitForResponse((r) => r.url().includes('/rest/api/3/mypermissions?projectId='))
  await open(member, `/projects/${key}`)
  await allowed
  await expect(member.getByText(/Noam Levy · Member/)).toBeVisible()
  await expect(files(member)).toHaveCount(0)
  expect((await member.request.get(own(key))).status()).toBe(403)

  // A server administrator gets from the project to the page with the limits.
  await open(page, `/projects/${key}`)
  await files(page).getByRole('link', { name: 'Limits for files' }).click()
  await expect(page).toHaveURL('/file-limits')
  await expect(row(page, key)).toContainText(/5 MB.*its own limit/)
})

test('a project without room refuses a file on the issue and says what to do', async ({ page }) => {
  const { issue, key } = await limited(page, 0)
  await open(page, '/browse/' + issue)
  const files = page.getByRole('region', { name: 'Files' })
  const input = page.locator('input[type=file]')
  await input.setInputFiles(steps)
  await expect(files.getByRole('alert')).toHaveText(/steps\.txt.* wasn’t added, because this project has no room for more files\. Delete files that nobody needs, or ask a server administrator for more room\./)
  // Only people who manage the project may know sizes.
  await expect(files.getByRole('alert')).not.toContainText(/\d/)
  await expect(files.getByRole('listitem')).toHaveCount(0)

  // Some room, but less than the file needs.
  expect((await page.request.put(own(key), { data: { limit: 5 } })).status()).toBe(204)
  await input.setInputFiles(steps)
  await expect(files.getByRole('alert')).toHaveText(/steps\.txt.* wasn’t added, because it doesn’t fit in the room that this project has left for files\. Choose a smaller file/)
  await expect(files.getByRole('alert')).not.toContainText(/\d/)
  await expect(files.getByRole('listitem')).toHaveCount(0)

  expect((await page.request.put(own(key), { data: { limit: null } })).status()).toBe(204)
  await input.setInputFiles(steps)
  await expect(files.getByRole('link', { name: 'steps.txt' })).toBeVisible()
  await expect(files.getByRole('alert')).not.toContainText('steps.txt')
})

test('a new issue in a project without room keeps its files for another try', async ({ page }) => {
  const { issue, key } = await limited(page, 0)
  await open(page, '/browse/' + issue)
  await page.getByRole('heading', { name: 'It breaks' }).waitFor()
  await page.locator('header').getByRole('button', { name: 'Create issue' }).press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.locator('input[type=file]').waitFor({ state: 'attached' })
  await dialog.getByLabel('Summary').fill('With a file')
  await dialog.locator('input[type=file]').setInputFiles(steps)
  await dialog.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(page.getByRole('dialog', { name: 'Issue created' })).toBeVisible()
  await expect(dialog.getByRole('alert')).toContainText(/steps\.txt.* wasn’t added, because this project has no room for more files/)

  expect((await page.request.put(own(key), { data: { limit: null } })).status()).toBe(204)
  await dialog.getByRole('button', { name: 'Try again', exact: true }).press('Enter')
  await expect(page).toHaveURL('/browse/' + issue.replace('-1', '-2'))
  await expect(page.getByRole('region', { name: 'Files' }).getByRole('link', { name: 'steps.txt' })).toBeVisible()
})

test('a picture for a text says the same when the project has no room', async ({ page }) => {
  const { issue } = await limited(page, 0)
  await open(page, '/browse/' + issue)
  await page.getByRole('button', { name: 'Add comment', exact: true }).click()
  await expect(page.getByRole('textbox', { name: 'Comment', exact: true })).toBeFocused()
  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Add a picture', exact: true }).click()
  await (await chooser).setFiles({ name: 'shop.png', mimeType: 'image/png', buffer: png })
  await expect(page.getByRole('alert').getByText(/shop\.png.* wasn’t added, because this project has no room for more files/)).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`limits for files fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    // One project that is full and has a long name, and one in the trash.
    const { key } = await limited(page, 0)
    expect((await page.request.put(`/rest/api/3/project/${key}`, { data: { name: 'Datenschutzgrundverordnung'.repeat(3) } })).status()).toBe(200)
    const { key: gone } = await limited(page, null)
    expect((await page.request.delete(`/rest/api/3/project/${gone}`)).status()).toBe(204)
    // Other tests leave hundreds of projects. These two show everything a row can.
    await page.route('**' + all, async (route) => {
      if (route.request().method() !== 'GET') return route.continue()
      const response = await route.fetch()
      const found = await response.json()
      await route.fulfill({ response, json: { ...found, projects: found.projects.filter((p: { key: string }) => [key, gone].includes(p.key)) } })
    })
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await open(page, '/file-limits', locale, theme)
    await expect(page.locator('html')).toHaveAttribute('dir', locale === 'he' ? 'rtl' : 'ltr')
    await expect(page.locator('main').getByRole('listitem')).toHaveCount(2)
    await expect(row(page, gone).getByRole('button')).toHaveCount(0)
    await check()

    await row(page, key).getByRole('button').press('Enter')
    const field = page.getByRole('dialog').getByRole('textbox')
    await expect(field).toBeFocused()
    await field.fill('1.5')
    await page.keyboard.press('Enter')
    await expect(field).toHaveAttribute('aria-invalid', 'true')
    await expect(field).toBeFocused()
    await check()
  })
}
