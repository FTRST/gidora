import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

async function setup(page: Page) {
  const request = page.request
  const key = await newIssue(request, { labels: ['old'] })
  const project = key.split('-')[0]!
  const path = '/rest/gidora/1/screens'
  const name = crypto.randomUUID()
  const fields = [{ key: 'labels', edit: true, required: true, create: false, page: false }]
  for (let i = 0; i < 5; i++) {
    const { version } = await (await request.get(path)).json()
    const response = await request.post(path, { data: { version, action: 'create', name, fields } })
    if (response.status() === 409) continue
    expect(response.status()).toBe(204)
    break
  }
  const screenId = (await (await request.get(path)).json()).screens.find((s: { name: string }) => s.name === name).id
  const transitions = [
    { id: '0', type: 'INITIAL', name: 'Start', toStatusReference: '1' },
    { id: '42', type: 'GLOBAL', name: 'Ship', toStatusReference: '3', transitionScreen: { ruleKey: 'system:transition-screen', parameters: { screenId } } },
  ]
  const statuses = ['1', '3'].map(statusReference => ({ statusReference }))
  const created = await request.post('/rest/api/3/workflows/create', { data: { workflows: [{ name, transitions, statuses }] } })
  const workflowId = (await created.json()).workflows[0].id
  expect((await request.put('/rest/gidora/1/project/' + project + '/workflow', { data: { workflowId } })).status()).toBe(204)
  return { key, project, workflowId, screenId }
}

test('cancel returns to the card and saving keeps the chosen position', async ({ page }) => {
  const { key, project } = await setup(page)
  const fields = { project: { key: project }, issuetype: { name: 'Bug' }, summary: 'Second', labels: ['ready'] }
  expect((await page.request.post('/rest/api/3/issue', { data: { fields } })).status()).toBe(201)
  expect((await page.request.post('/rest/api/3/issue/' + project + '-2/transitions', { data: { transition: { id: '42' } } })).status()).toBe(204)
  await open(page, '/board?project=' + project)
  const dialog = page.getByRole('dialog')
  async function choose() {
    await page.getByRole('button', { name: 'Move ' + key, exact: true }).press('Enter')
    await dialog.getByLabel('Status').selectOption({ label: 'Done' })
    await dialog.getByLabel('Position').selectOption({ label: 'Bottom' })
    await dialog.getByRole('button', { name: 'Move', exact: true }).press('Enter')
    await expect(dialog.getByLabel('Labels *')).toHaveValue('old')
  }
  await choose()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByRole('link', { name: new RegExp(key) })).toBeFocused()
  await expect(page.locator('main').getByRole('status')).toContainText('Nothing changed')
  await choose()
  await page.route('**/issue/*/transitions', route => route.fulfill({ status: 400, json: { errors: { labels: 'Invalid' } } }), { times: 1 })
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByLabel('Labels *')).toHaveAttribute('aria-invalid', 'true')
  await expect(dialog.getByLabel('Labels *')).toBeFocused()
  await dialog.getByLabel('Labels *').fill('released')
  await dialog.getByRole('button', { name: 'Save' }).click()
  // The editor in it has a status of its own.
  await expect(dialog).toBeHidden()
  await expect(page.locator('main').getByRole('status')).toContainText('position 2')
  const saved = await page.request.get('/rest/api/3/issue/' + key)
  expect((await saved.json()).fields.labels).toEqual(['released'])
  await page.reload()
  await expect(page.locator('main li').last()).toContainText(key)
})

test('dragging waits for the screen and discarding leaves the card in place', async ({ page, isMobile }) => {
  const { key, project } = await setup(page)
  await open(page, '/board?project=' + project)
  const link = page.getByRole('link', { name: new RegExp(key) })
  const from = page.locator('main section').filter({ has: page.getByRole('heading', { name: /To Do/ }) })
  const target = isMobile ? page.getByRole('button', { name: 'Done (0)' }) : page.getByRole('heading', { name: /Done 0/ })
  await link.dragTo(target)
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Labels *').fill('unsaved')
  await expect(page.locator('main section').first()).toContainText(key)
  await page.keyboard.press('Escape')
  await dialog.getByRole('button', { name: 'Discard', exact: true }).click()
  await expect(link).toBeFocused()
  await expect(from).toContainText(key)
})

for (const from of ['board', 'issue'] as const) {
  test(`says when a move from the ${from} ends access`, async ({ page }) => {
    const { key, project } = await setup(page)
    await open(page, from === 'board' ? '/board?project=' + project : '/browse/' + key)
    const dialog = page.getByRole('dialog')
    const main = page.getByRole('main')
    if (from === 'board') {
      await page.getByRole('button', { name: 'Move ' + key, exact: true }).press('Enter')
      await dialog.getByLabel('Status').selectOption({ label: 'Done' })
      await dialog.getByRole('button', { name: 'Move', exact: true }).press('Enter')
    } else {
      await main.getByRole('button', { name: 'Edit: Status' }).click()
      await main.getByRole('combobox', { name: 'Status' }).selectOption('42')
      await main.getByRole('button', { name: 'Save', exact: true }).click()
    }
    await expect(dialog.getByLabel('Labels *')).toHaveValue('old')
    await page.route(/\/rest\/api\/3\/issue\/[^/?]+(\?.*)?$/, route => route.fulfill({ status: 404, json: {} }))
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(main.getByText('Changes saved. You can no longer see this issue.')).toBeVisible()
    await expect(page.getByRole('link', { name: new RegExp(key) })).toHaveCount(0)
  })
}

test('a move can drop its screen in the workflow editor', async ({ page }) => {
  const { workflowId, screenId } = await setup(page)
  await open(page, '/workflows/' + workflowId)
  const edit = page.getByRole('main').getByRole('button', { name: 'Edit move' }).last()
  await edit.click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Transition screen')).toHaveValue(screenId)
  await dialog.getByLabel('Transition screen').selectOption('')
  await dialog.getByRole('button', { name: 'Apply' }).click()
  await page.getByRole('main').getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toBeVisible()
  await page.reload()
  await edit.click()
  await expect(dialog.getByLabel('Transition screen')).toHaveValue('')
})

for (const [locale, theme, status, save, labels] of [['en', 'dark', 'Status', 'Save', 'Labels'], ['de', 'light', 'Status', 'Speichern', 'Stichwörter'], ['he', 'light', 'סטטוס', 'שמירה', 'תוויות']] as const) {
  test('transition fields fit and are accessible in ' + locale, async ({ page }) => {
    const { key } = await setup(page)
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/browse/' + key, locale, theme)
    const main = page.getByRole('main')
    await main.getByRole('button', { name: new RegExp(': ' + status) }).click()
    await main.getByRole('combobox', { name: status }).selectOption('42')
    await main.getByRole('button', { name: save, exact: true }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel(labels)).toHaveValue('old')
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect(await dialog.evaluate(d => Math.max(d.scrollWidth - d.clientWidth, ...[...d.querySelectorAll('div')]
      .filter(e => getComputedStyle(e).overflowY === 'auto').map(e => e.scrollWidth - e.clientWidth)))).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    await dialog.getByRole('button', { name: save, exact: true }).click()
    await expect(dialog).toBeHidden()
  })
}
