import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

async function project(page: Page, columns: { name: string; statuses: string[] }[]) {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  expect((await page.request.put(`/rest/gidora/1/project/${key}/board-columns`, { data: { columns } })).status()).toBe(204)
  return { issue, key }
}
const result = (page: Page) => page.locator('main').getByRole('status')

test('dropping a card asks for a status if the column has several', async ({ page, isMobile }) => {
  test.skip(isMobile, 'Phones show one column at a time. The Move dialog lists every status.')
  const { issue, key } = await project(page, [{ name: 'New', statuses: ['1'] }, { name: 'Under way', statuses: ['2', '3'] }])
  await open(page, `/board?project=${key}`)
  const card = page.getByRole('link', { name: new RegExp(issue) })
  await card.dragTo(page.locator('section[data-column="2"]'))
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Status').getByRole('option')).toHaveText(['In Progress', 'Done'])
  await dialog.getByLabel('Status').selectOption({ label: 'Done' })
  await dialog.getByRole('button', { name: 'Move', exact: true }).click()
  await expect(result(page)).toContainText(`Moved ${issue} to Done, position 1`)
  await page.reload()
  await expect(page.locator('section[data-column="2"]').getByRole('link')).toContainText(/Status Done/)
})

test('takes the only status that the workflow allows', async ({ page, isMobile }) => {
  test.skip(isMobile, 'Phones show one column at a time.')
  const { issue, key } = await project(page, [{ name: 'New', statuses: ['1'] }, { name: 'Under way', statuses: ['2', '3'] }])
  await page.route('**/issue/*/transitions', async (route) => {
    if (route.request().method() !== 'GET') return route.continue()
    const reply = await route.fetch()
    const { transitions } = await reply.json()
    await route.fulfill({ response: reply, json: { transitions: transitions.filter((m: { to: { id: string } }) => m.to.id === '3') } })
  })
  await open(page, `/board?project=${key}`)
  await page.getByRole('link', { name: new RegExp(issue) }).dragTo(page.locator('section[data-column="2"]'))
  await expect(result(page)).toContainText(`Moved ${issue} to Done, position 1`)
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('the board says which issues have no column', async ({ page }) => {
  const { key } = await project(page, [{ name: 'Finished', statuses: ['3'] }])
  await open(page, `/board?project=${key}`)
  await expect(page.locator('main')).toContainText('Issues not shown because their status has no column: 1. To Do')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the columns page in ${locale}, ${theme} fits the window and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { key } = await project(page, [{ name: 'x'.repeat(60), statuses: ['1'] }, { name: 'עמודה', statuses: ['2'] }])
    await open(page, `/projects/${key}/columns`, locale, theme)
    await expect(page.locator('main li')).toHaveCount(2)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}

test('an administrator groups statuses, and can go back to one column each', async ({ page }) => {
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  await open(page, `/board?project=${key}`)
  await page.getByRole('link', { name: 'Board columns' }).click()
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await button('Remove column 2').click()
  await expect(page.getByLabel('Column 2')).toBeFocused()
  await expect(page.locator('main').getByRole('status')).toContainText('not on the board')
  await page.getByLabel('Column 2').fill('')
  await button('Save').click()
  await expect(page.getByLabel('Column 2')).toBeFocused()
  await page.getByLabel('Column 2').fill('Working')
  await page.getByLabel('In Progress').selectOption({ label: 'Working' })
  await button('Move column 2 up').click()
  await expect(page.getByLabel('Column 1')).toHaveValue('Working')
  await button('Save').click()
  await expect(page.getByRole('alert')).toContainText('Columns saved.')
  await page.reload()
  await expect(page.getByLabel('Column 1')).toHaveValue('Working')
  await expect(page.getByLabel('In Progress').locator('option:checked')).toHaveText('Working')
  await button('One column per status').click()
  await expect(page.getByLabel('Column 3')).toHaveValue('Done')
})

test('a member cannot change the columns', async ({ page }) => {
  const { key } = await project(page, [{ name: 'All', statuses: ['1', '2', '3'] }])
  await page.route('**/rest/api/3/mypermissions?*', async (route) => {
    const reply = await route.fetch()
    const json = await reply.json()
    json.permissions.ADMINISTER_PROJECTS.havePermission = false
    await route.fulfill({ response: reply, json })
  })
  await open(page, `/projects/${key}/columns`)
  await expect(page.locator('main')).toContainText('Only administrators of this project')
  await expect(page.getByRole('button', { name: 'Save' })).toHaveCount(0)
})
