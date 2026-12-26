import AxeBuilder from '@axe-core/playwright'
import { expect, test as base, type APIRequestContext, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const path = '/rest/api/3/field'
const type = 'com.atlassian.jira.plugin.system.customfieldtypes:datetime'

interface Subject { key: string; id: string; name: string }
const test = base.extend<{ subject: Subject }>({
  subject: async ({ page }, use) => {
    const key = await newIssue(page.request)
    const name = 'Release ' + key
    const reply = await page.request.post(path, { data: { name, type } })
    expect(reply.status()).toBe(201)
    const { id } = await reply.json()
    await use({ key, id, name })
    await page.request.post(`${path}/${id}/trash`)
    await page.request.delete(`${path}/${id}`, { maxRedirects: 0 })
  },
})

async function put(request: APIRequestContext, { key, id }: Subject, value: string | null) {
  expect((await request.put('/rest/api/3/issue/' + key, { data: { fields: { [id]: value } } })).status()).toBe(204)
}
async function stored(request: APIRequestContext, { key, id }: Subject) {
  return (await (await request.get(`/rest/api/3/issue/${key}?fields=${id}`)).json()).fields[id]
}
async function changes(request: APIRequestContext, { key }: Subject) {
  return (await (await request.get(`/rest/api/3/issue/${key}/changelog`)).json()).total
}
const editButton = (page: Page, { name }: Subject) => page.getByRole('button', { name: 'Edit: ' + name })
const input = (page: Page, { name }: Subject) => page.getByLabel(name, { exact: true })
const save = (page: Page) => page.getByRole('button', { name: 'Save', exact: true })

test.describe('in Berlin', () => {
  test.use({ timezoneId: 'Europe/Berlin' })

  test('shows and saves a moment in the time zone of the browser', async ({ page, subject }) => {
    await put(page.request, subject, '2027-01-31T09:00:00.000+0000')
    await open(page, '/browse/' + subject.key)
    await expect(editButton(page, subject)).toContainText(/Jan 31, 2027, 10:00\sAM/)
    await editButton(page, subject).click()
    await expect(input(page, subject)).toHaveValue('2027-01-31T10:00')
    await expect(input(page, subject)).toHaveAccessibleDescription(/Europe\/Berlin \(UTC\+01:00\)/)
    await input(page, subject).fill('2027-07-01T18:30')
    await expect(input(page, subject)).toHaveAccessibleDescription(/UTC\+02:00/)
    await save(page).click()
    await expect(editButton(page, subject)).toContainText(/Jul 1, 2027, 6:30\sPM/)
    expect(await stored(page.request, subject)).toBe('2027-07-01T16:30:00.000+0000')
    await page.getByRole('button', { name: 'History' }).click()
    const change = page.locator('dl > div').filter({ hasText: subject.name }).last()
    await expect(change).toContainText(/Jan 31, 2027, 10:00\sAM GMT\+1.*Jul 1, 2027, 6:30\sPM GMT\+2/)
  })

  test('refuses a time that the clocks skip', async ({ page, subject }) => {
    await put(page.request, subject, '2027-03-27T09:00:00.000+0000')
    await open(page, '/browse/' + subject.key)
    await editButton(page, subject).click()
    await input(page, subject).fill('2027-03-28T02:30')
    await save(page).click()
    await expect(page.getByRole('alert').getByText('The clocks skip this time.')).toBeVisible()
    await expect(input(page, subject)).toBeFocused()
    await input(page, subject).fill('2027-03-28T03:00')
    await save(page).click()
    await expect(editButton(page, subject)).toContainText(/Mar 28, 2027, 3:00\sAM/)
    expect(await stored(page.request, subject)).toBe('2027-03-28T01:00:00.000+0000')
  })

  test('keeps the hour that comes twice, and seconds, unless the time changes', async ({ page, subject }) => {
    const second = '2027-10-31T01:30:45.678+0000'
    await put(page.request, subject, second)
    const before = await changes(page.request, subject)
    await open(page, '/browse/' + subject.key)
    await editButton(page, subject).click()
    await expect(input(page, subject)).toHaveValue('2027-10-31T02:30')
    await expect(input(page, subject)).toHaveAccessibleDescription(/UTC\+01:00/)
    await save(page).click()
    await expect(editButton(page, subject)).toBeFocused()
    expect(await stored(page.request, subject)).toBe(second)

    // Edit all, with another field changed and this one changed and put back.
    await page.getByRole('button', { name: 'Edit all' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Summary').fill('Later')
    await dialog.getByRole('button', { name: 'More fields' }).click()
    const field = dialog.getByLabel(subject.name, { exact: true })
    await field.fill('2027-10-31T05:00')
    await field.fill('2027-10-31T02:30')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByRole('heading', { name: 'Later' })).toBeVisible()
    expect(await stored(page.request, subject)).toBe(second)
    expect(await changes(page.request, subject)).toBe(before + 1)

    // Another time in the same hour stays in the second one.
    await editButton(page, subject).click()
    await input(page, subject).fill('2027-10-31T02:45')
    await save(page).click()
    await expect(editButton(page, subject)).toContainText(/2:45\sAM/)
    expect(await stored(page.request, subject)).toBe('2027-10-31T01:45:00.000+0000')

    // A new value takes the first one, and the hint says so.
    await put(page.request, subject, null)
    await page.reload()
    await page.getByRole('button', { name: 'Show empty fields' }).click()
    await editButton(page, subject).click()
    await input(page, subject).fill('2027-10-31T02:30')
    await expect(input(page, subject)).toHaveAccessibleDescription(/UTC\+02:00/)
    await save(page).click()
    await expect(editButton(page, subject)).toContainText(/2:30\sAM/)
    expect(await stored(page.request, subject)).toBe('2027-10-31T00:30:00.000+0000')
  })

  test('a date without a time is refused and does not clear the value', async ({ page, subject }) => {
    await put(page.request, subject, '2027-01-31T09:00:00.000+0000')
    await open(page, '/browse/' + subject.key)
    await editButton(page, subject).click()
    // The month comes first in English.
    await input(page, subject).press('Delete')
    await expect(input(page, subject)).toHaveValue('')
    await input(page, subject).press('Enter')
    await expect(page.getByRole('alert').getByText('Enter a date and a time.')).toBeVisible()
    expect(await stored(page.request, subject)).toBe('2027-01-31T09:00:00.000+0000')
    await input(page, subject).fill('')
    await save(page).click()
    await expect(input(page, subject)).toHaveCount(0)
    await expect(editButton(page, subject)).toHaveCount(0)
    expect(await stored(page.request, subject)).toBe(null)
  })
})

test.describe('in Kolkata', () => {
  test.use({ timezoneId: 'Asia/Kolkata' })

  test('creates an issue with a moment and finds it by the time in UTC', async ({ page, subject }) => {
    await open(page, '/browse/' + subject.key)
    await page.getByRole('heading', { name: 'It breaks' }).waitFor()
    await page.getByRole('button', { name: 'Create issue' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Summary').fill('With a time')
    await dialog.getByRole('button', { name: 'More fields' }).click()
    const field = dialog.getByLabel(subject.name, { exact: true })
    await expect(field).toHaveAccessibleDescription(/Asia\/(Kolkata|Calcutta) \(UTC\+05:30\)/)
    await field.fill('2027-02-01T03:00')
    await dialog.getByRole('button', { name: 'Create', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'With a time' })).toBeVisible()
    await expect(editButton(page, subject)).toContainText(/Feb 1, 2027, 3:00\sAM/)

    const reference = `cf[${subject.id.split('_')[1]}]`
    const search = (jql: string) => open(page, `/search?jql=${encodeURIComponent(jql)}&columns=issuekey,summary,${subject.id}`)
    await search(`${reference} = "2027-01-31 21:30" ORDER BY ${reference}`)
    await expect(page.getByText(/Feb 1, 2027, 3:00\sAM/).filter({ visible: true })).toBeVisible()
    await search(`${reference} >= 2027-02-01`)
    await expect(page.getByText('With a time').filter({ visible: true })).toHaveCount(0)
  })
})

test('an administrator adds the field', async ({ page }) => {
  const name = 'Meeting ' + Date.now()
  await open(page, '/fields')
  await page.getByRole('button', { name: 'Add field' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill(name)
  await dialog.getByLabel('Type').selectOption({ label: 'Date and time' })
  await dialog.getByRole('button', { name: 'Add field' }).click()
  const row = page.getByRole('listitem').filter({ hasText: name })
  await expect(row).toContainText('Date and time')
  const id = await row.locator('p').first().getAttribute('id')
  await page.request.post(`${path}/${id}/trash`)
  await page.request.delete(`${path}/${id}`, { maxRedirects: 0 })
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test.describe(`in ${locale}, ${theme}`, () => {
    test.use({ timezoneId: 'America/Argentina/ComodRivadavia' })

    test('the editor and the history fit at 320px and pass accessibility checks', async ({ page, subject }) => {
      await page.setViewportSize({ width: 320, height: 700 })
      await put(page.request, subject, '2027-01-31T09:00:00.000+0000')
      await open(page, '/browse/' + subject.key, locale, theme)
      const checks = async () => {
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
      }
      await page.locator('[data-edit]').filter({ hasText: subject.name }).click()
      const field = input(page, subject)
      await expect(field).toHaveValue('2027-01-31T06:00')
      expect((await field.boundingBox())!.height).toBeGreaterThanOrEqual(44)
      await checks()
      await field.press('Escape')
      await page.getByRole('button', { name: { en: 'History', de: 'Verlauf', he: 'היסטוריה' }[locale] }).click()
      await expect(page.locator('dd').filter({ hasText: '2027' })).toBeVisible()
      await checks()
    })
  })
}
