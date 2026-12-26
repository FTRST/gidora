import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const flows = '/rest/api/3/workflows'
const main = (page: Page) => page.locator('main')
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

/** Adds a workflow whose second status is new, so that no other test uses it. */
async function newFlow(page: Page) {
  const name = crypto.randomUUID()
  const status = crypto.randomUUID()
  const reply = await page.request.post(flows + '/create', { data: {
    statuses: [{ statusReference: 'own', name: status, statusCategory: 'IN_PROGRESS' }],
    workflows: [{ name, statuses: [{ statusReference: '1' }, { statusReference: 'own' }], transitions: [
      { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: '1' },
      { id: '1', name: 'Open', type: 'GLOBAL', toStatusReference: '1' },
      { id: '2', name: 'Start', type: 'GLOBAL', toStatusReference: 'own' },
    ] }],
  } })
  expect(reply.status(), await reply.text()).toBe(200)
  const { workflows, statuses } = await reply.json()
  return { name, status, id: workflows[0].id as string, statusId: statuses.find((s: { name: string }) => s.name === status).id as string }
}
async function rename(page: Page, id: string, name: string, version: number) {
  expect((await page.request.put(`/rest/gidora/1/workflow/${id}/name`, { data: { name, version } })).status()).toBe(200)
}

test('rename a workflow and keep the draft', async ({ page }) => {
  const { id, name, status } = await newFlow(page)
  const other = await newFlow(page)
  await open(page, '/workflows/' + id)
  const row = page.locator('main ol > li').filter({ has: page.getByRole('heading', { name: status }) })
  await row.getByRole('button', { name: 'Make starting status' }).click()
  await button(page, 'Rename workflow').click()
  const dialog = page.getByRole('dialog')
  const field = dialog.getByLabel('Workflow name')
  await expect(field).toHaveValue(name)
  await field.fill(other.name.toUpperCase())
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByText(/Choose a unique workflow name/)).toBeVisible()
  await expect(field).toBeFocused()
  await field.fill(name + ' new')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('heading', { level: 1, name: name + ' new' })).toBeVisible()
  await expect(page).toHaveTitle(new RegExp(name + ' new'))
  await expect(row.getByText('Starting status', { exact: true }).first()).toBeVisible()
  await button(page, 'Save').click()
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('heading', { level: 1, name: name + ' new' })).toBeVisible()
  await expect(row.getByRole('button', { name: 'Make starting status' })).toHaveCount(0)
})

test('a second rename keeps the typed name until the person reloads', async ({ page }) => {
  const { id, name } = await newFlow(page)
  await open(page, '/workflows/' + id)
  await rename(page, id, name + ' theirs', 1)
  await button(page, 'Rename workflow').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Workflow name').fill(name + ' mine')
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByText(/Someone else changed this workflow/)).toBeVisible()
  await expect(dialog.getByLabel('Workflow name')).toHaveValue(name + ' mine')
  await expect(dialog.getByRole('button', { name: 'Save' })).toHaveCount(0)
  await expect(dialog.getByRole('button', { name: 'Reload' })).toBeFocused()
  await dialog.getByRole('button', { name: 'Reload' }).click()
  await expect(page.getByRole('heading', { level: 1, name: name + ' theirs' })).toBeVisible()
})

test('a shared status that someone else changed is not overwritten', async ({ page }) => {
  const { id, status, statusId } = await newFlow(page)
  await open(page, '/workflows/' + id)
  const row = page.locator('main ol > li').nth(1)
  await row.getByRole('button', { name: 'Edit status' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Status name').fill(status + ' mine')
  await dialog.getByRole('button', { name: 'Apply' }).click()

  // Another failure first: trying again must still compare with what was on the page.
  await page.route('**/rest/gidora/1/statuses', route => route.fulfill({ status: 500, json: {} }), { times: 1 })
  await button(page, 'Save').click()
  await expect(page.getByText(/Shared status changes failed/)).toBeVisible()
  expect((await page.request.put('/rest/api/3/statuses', { data: { statuses: [{ id: statusId, name: status + ' theirs', statusCategory: 'DONE' }] } })).status()).toBe(204)
  await button(page, 'Save').click()
  await expect(page.getByText(/someone else changed one of them/)).toBeVisible()
  await expect(row.getByRole('heading', { level: 2 })).toHaveText(status + ' mine')
  await expect(button(page, 'Save')).toHaveCount(0)
  await button(page, 'Reload').click()
  await expect(row.getByRole('heading', { level: 2 })).toHaveText(status + ' theirs')
})

test('switching a workflow that someone else switched asks to reload', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  const mine = await newFlow(page)
  const theirs = await newFlow(page)
  await open(page, '/projects/' + key)
  await button(page, 'Change workflow').click()
  const dialog = page.getByRole('dialog')
  const select = dialog.getByLabel('Workflow', { exact: true })
  await select.selectOption({ label: mine.name })
  for (const name of ['In Progress', 'Done']) await dialog.getByLabel(name).selectOption({ label: mine.status })
  expect((await page.request.put(`/rest/gidora/1/project/${key}/workflow`, { data: { workflowId: theirs.id } })).status()).toBe(204)
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByText(/Someone else changed this project’s workflow/)).toBeVisible()
  await expect(select.locator('option:checked')).toHaveText(mine.name)
  await dialog.getByRole('button', { name: 'Reload' }).click()
  await expect(select.locator('option:checked')).toHaveText(theirs.name)
  await expect(dialog.getByText(/Someone else/)).toHaveCount(0)
  await select.selectOption({ label: mine.name })
  await dialog.getByLabel(theirs.status).selectOption({ label: mine.status })
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog).toBeHidden()
  await expect(main(page).locator('bdi').getByText(mine.name, { exact: true })).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`conflicts fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    const key = (await newIssue(page.request)).split('-')[0]!
    const { id, name } = await newFlow(page)
    await open(page, `/projects/${key}/columns`, locale, theme)
    const columns = main(page).getByRole('textbox')
    await expect(columns).toHaveCount(3)
    await columns.first().fill('Mine')
    expect((await page.request.put(`/rest/gidora/1/project/${key}/board-columns`, { data: { columns: [{ name: 'Theirs', statuses: ['1'] }] } })).status()).toBe(204)
    await main(page).locator('button[type=submit]').click()
    await expect(main(page).locator('button[type=submit]')).toHaveCount(0)
    await expect(columns.first()).toHaveValue('Mine')
    await check()
    await page.locator('#board-columns > p[role=alert] + button').click()
    await expect(columns).toHaveCount(1)
    await expect(columns).toHaveValue('Theirs')

    await page.goto('/workflows/' + id)
    await expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
    await rename(page, id, 'x'.repeat(200) + name, 1)
    await main(page).getByRole('heading', { level: 1 }).locator('xpath=following-sibling::button').click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('textbox').fill(name + ' mine')
    await dialog.locator('footer button').last().click()
    await expect(dialog.locator('p[role=alert]')).not.toBeEmpty()
    await check()
    await dialog.locator('footer button').last().click()
    await expect(page.getByRole('heading', { level: 1, name: 'x'.repeat(200) + name })).toBeVisible()
    await check()
  })
}
