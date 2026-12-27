import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

async function project(page: Page) {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  const boards = await page.request.get('/rest/agile/1.0/board?projectKeyOrId=' + key)
  const originBoardId = (await boards.json()).values[0].id
  async function sprint(name: string) {
    const made = await page.request.post('/rest/agile/1.0/sprint', { data: { name, originBoardId } })
    expect(made.status()).toBe(201)
    return (await made.json()).id as number
  }
  return { issue, key, sprint }
}

const edit = (page: Page) => page.getByRole('button', { name: /Edit: Sprint/i })
const choice = (page: Page) => page.getByRole('combobox', { name: 'Sprint', exact: true })
const dialog = (page: Page) => page.getByRole('dialog')

test('create in a sprint, move to another and return to the backlog', async ({ page }) => {
  const { issue, key, sprint } = await project(page)
  const other = await project(page)
  await other.sprint('Elsewhere')
  await sprint('Later')
  const now = await sprint('Now')
  const data = { state: 'active', startDate: '2027-01-01T00:00:00Z', endDate: '2027-01-15T00:00:00Z' }
  expect((await page.request.post('/rest/agile/1.0/sprint/' + now, { data })).status()).toBe(200)
  await open(page, '/browse/' + issue)
  await expect(edit(page)).toContainText('Backlog')
  await page.locator('header').getByRole('button', { name: 'Create issue' }).click()
  await expect(choice(page).getByRole('option')).toHaveText(['Backlog', 'Now', 'Later'])
  await choice(page).selectOption({ label: 'Now' })
  const projectField = dialog(page).getByLabel('Project')
  const original = await projectField.inputValue()
  await projectField.selectOption({ label: `Demo shop (${other.key})` })
  await expect(choice(page).getByRole('option')).toHaveText(['Backlog', 'Elsewhere'])
  await projectField.selectOption(original)
  await expect(choice(page)).toHaveValue('')
  await choice(page).selectOption({ label: 'Now' })
  await dialog(page).getByLabel('Summary').fill('Scheduled')
  await dialog(page).getByRole('button', { name: 'Create', exact: true }).click()
  await expect(page).toHaveURL(new RegExp('/browse/' + key + '-2$'))
  await expect(edit(page)).toContainText('Now')
  for (const label of ['Later', 'Backlog']) {
    await edit(page).press('Enter')
    await choice(page).selectOption({ label })
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(edit(page)).toContainText(label)
  }
})

test('a deleted sprint refreshes the choices without losing the draft', async ({ page }) => {
  const { issue, sprint } = await project(page)
  const id = await sprint('Gone')
  await sprint('Remaining')
  await open(page, '/browse/' + issue)
  await edit(page).waitFor()
  await page.locator('header').getByRole('button', { name: 'Create issue' }).click()
  await choice(page).selectOption({ label: 'Gone' })
  await dialog(page).getByLabel('Summary').fill('Keep this')
  expect((await page.request.delete('/rest/agile/1.0/sprint/' + id)).status()).toBe(204)
  await dialog(page).getByRole('button', { name: 'Create', exact: true }).click()
  await expect(choice(page)).toHaveAttribute('aria-invalid', 'true')
  await expect(choice(page).getByRole('option')).toHaveText(['Backlog', 'Remaining'])
  await expect(dialog(page).getByLabel('Summary')).toHaveValue('Keep this')
})

test('closed sprints stay in history and a stale move can be retried', async ({ page }) => {
  const { issue, sprint } = await project(page)
  const past = await sprint('Past')
  const gone = await sprint('Gone')
  await sprint('Remaining')
  const path = '/rest/agile/1.0/sprint/' + past
  expect((await page.request.post(path + '/issue', { data: { issues: [issue] } })).status()).toBe(204)
  const data = { state: 'active', startDate: '2027-01-01T00:00:00Z', endDate: '2027-01-15T00:00:00Z' }
  expect((await page.request.post(path, { data })).status()).toBe(200)
  expect((await page.request.post(path, { data: { state: 'closed' } })).status()).toBe(200)
  await open(page, '/browse/' + issue)
  await expect(edit(page)).toContainText('Past')
  await edit(page).click()
  await expect(choice(page).getByRole('option')).toHaveText(['Backlog', 'Gone', 'Remaining'])
  await choice(page).selectOption({ label: 'Gone' })
  expect((await page.request.delete('/rest/agile/1.0/sprint/' + gone)).status()).toBe(204)
  const save = page.getByRole('button', { name: 'Save', exact: true })
  await save.click()
  await expect(choice(page)).toHaveAttribute('aria-invalid', 'true')
  await expect(choice(page).getByRole('option')).toHaveText(['Backlog', 'Remaining'])
  await choice(page).selectOption({ label: 'Remaining' })
  await save.click()
  await expect(edit(page)).toContainText('Remaining')
  await expect(edit(page)).toContainText('Past')
})

test('without scheduling permission the sprint stays text', async ({ page }) => {
  const { issue, sprint } = await project(page)
  const id = await sprint('Read only')
  expect((await page.request.post('/rest/agile/1.0/sprint/' + id + '/issue', { data: { issues: [issue] } })).status()).toBe(204)
  await page.route('**/mypermissions*', async route => {
    const response = await route.fetch()
    const json = await response.json()
    json.permissions.SCHEDULE_ISSUES = { havePermission: false }
    await route.fulfill({ response, json })
  })
  await open(page, '/browse/' + issue)
  await expect(page.getByRole('region', { name: 'Details' }).getByText('Read only', { exact: true })).toBeVisible()
  await expect(edit(page)).toHaveCount(0)
  await page.locator('header').getByRole('button', { name: 'Create issue' }).click()
  await dialog(page).getByLabel('Priority').waitFor()
  await expect(choice(page)).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`sprint choice in ${locale} fits and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { issue, sprint } = await project(page)
    const id = await sprint('אב' + 'x'.repeat(253))
    expect((await page.request.post('/rest/agile/1.0/sprint/' + id + '/issue', { data: { issues: [issue] } })).status()).toBe(204)
    await open(page, '/browse/' + issue, locale, theme)
    async function check() {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    const button = page.getByRole('button', { name: /x{20}/ })
    await button.waitFor()
    await check()
    await button.click()
    const field = page.getByRole('combobox', { name: locale === 'he' ? 'ספרינט' : 'Sprint' })
    await expect(field).toHaveValue(String(id))
    await check()
    await field.press('Escape')
    await expect(button).toBeFocused()
    // The narrowest screens have this button in the menu.
    if (isMobile) {
      const menu = { en: 'Open the main menu', de: 'Hauptmenü öffnen', he: 'פתיחת התפריט הראשי' }
      await page.getByRole('button', { name: menu[locale] }).click()
    }
    const create = { en: 'Create issue', de: 'Vorgang erstellen', he: 'יצירת משימה' }
    await page.getByRole('button', { name: create[locale] }).click()
    await field.selectOption(String(id))
    await check()
  })
}
