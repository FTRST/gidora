import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

/** A project whose move to Done has a screen, and one more resolution. */
async function setup(page: Page, required = false) {
  const request = page.request
  const key = await newIssue(request)
  const project = key.split('-')[0]!
  const name = crypto.randomUUID()
  const resolution = 'R' + name.slice(0, 8)
  const resolutionId = (await (await request.post('/rest/api/3/resolution', { data: { name: resolution } })).json()).id
  const path = '/rest/gidora/1/screens'
  const fields = ['resolution', 'comment'].map(key => ({ key, edit: true, required, create: false, page: false }))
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
    { id: '42', type: 'GLOBAL', name: 'Close', toStatusReference: '3', transitionScreen: { ruleKey: 'system:transition-screen', parameters: { screenId } } },
  ]
  const statuses = ['1', '3'].map(statusReference => ({ statusReference }))
  const created = await request.post('/rest/api/3/workflows/create', { data: { workflows: [{ name, transitions, statuses }] } })
  const workflowId = (await created.json()).workflows[0].id
  expect((await request.put('/rest/gidora/1/project/' + project + '/workflow', { data: { workflowId } })).status()).toBe(204)
  return { key, project, resolution, resolutionId }
}

/** What the server has now. */
async function saved(page: Page, key: string) {
  const { fields } = await (await page.request.get('/rest/api/3/issue/' + key)).json()
  const { comments } = await (await page.request.get('/rest/api/3/issue/' + key + '/comment')).json()
  return { status: fields.status.id, resolution: fields.resolution?.name, comments: comments.length }
}

test('a move from the issue saves the comment and the resolution', async ({ page }) => {
  const { key, resolution } = await setup(page)
  await open(page, '/browse/' + key)
  const main = page.getByRole('main')
  await expect(main.getByText('No comments yet')).toBeVisible()
  await main.getByRole('button', { name: 'Edit: Status' }).click()
  await main.getByRole('combobox', { name: 'Status' }).selectOption('42')
  await main.getByRole('button', { name: 'Save', exact: true }).click()
  const dialog = page.getByRole('dialog')
  // Not required: the default is chosen already.
  await expect(dialog.getByLabel('Resolution').locator('option:checked')).toHaveText('Done')
  await dialog.getByLabel('Resolution').selectOption({ label: resolution })
  await dialog.getByLabel('Comment').fill('Nobody needs this any more.')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(main.getByText(resolution)).toBeVisible()
  await expect(main.getByText('Nobody needs this any more.')).toBeVisible()
  expect(await saved(page, key)).toEqual({ status: '3', resolution, comments: 1 })
  await main.getByRole('button', { name: 'History' }).click()
  await expect(main.getByRole('listitem').filter({ hasText: 'Resolution' })).toContainText(resolution)
})

test('a move from the board asks for what is required', async ({ page }) => {
  const { key, project, resolution, resolutionId } = await setup(page, true)
  await open(page, '/board?project=' + project)
  await page.getByRole('button', { name: 'Move ' + key, exact: true }).press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Status').selectOption({ label: 'Done' })
  await dialog.getByRole('button', { name: 'Move', exact: true }).press('Enter')
  await expect(dialog.getByLabel('Resolution *')).toHaveValue('')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog.getByLabel('Resolution *')).toHaveAttribute('aria-invalid', 'true')
  await expect(dialog.getByLabel('Resolution *')).toBeFocused()
  await dialog.getByLabel('Resolution *').selectOption(resolutionId)
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog.getByText('Write a comment first.')).toBeVisible()
  await expect(dialog.getByLabel('Comment *')).toBeFocused()
  expect(await saved(page, key)).toEqual({ status: '1', resolution: undefined, comments: 0 })
  await dialog.getByLabel('Comment *').fill('Too late.')
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog).toBeHidden()
  expect(await saved(page, key)).toEqual({ status: '3', resolution, comments: 1 })
})

test('a refused move keeps the text', async ({ page }) => {
  const { key } = await setup(page)
  await open(page, '/browse/' + key)
  const main = page.getByRole('main')
  await main.getByRole('button', { name: 'Edit: Status' }).click()
  await main.getByRole('combobox', { name: 'Status' }).selectOption('42')
  await main.getByRole('button', { name: 'Save', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Comment').fill('Please keep me.')
  await page.route('**/issue/*/transitions', route => route.fulfill({ status: 400, json: { errors: { comment: 'Refused' } } }), { times: 1 })
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog.getByLabel('Comment')).toHaveAttribute('aria-invalid', 'true')
  await expect(dialog.getByLabel('Comment')).toContainText('Please keep me.')
  expect(await saved(page, key)).toEqual({ status: '1', resolution: undefined, comments: 0 })
})

for (const [locale, theme, status, save, comment, resolution] of [
  ['en', 'dark', 'Status', 'Save', 'Comment', 'Resolution'],
  ['de', 'light', 'Status', 'Speichern', 'Kommentar', 'Lösung'],
  ['he', 'light', 'סטטוס', 'שמירה', 'תגובה', 'פתרון'],
] as const) {
  test('comment and resolution fit and are accessible in ' + locale, async ({ page }) => {
    const { key } = await setup(page, true)
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/browse/' + key, locale, theme)
    const main = page.getByRole('main')
    await main.getByRole('button', { name: new RegExp(': ' + status) }).click()
    await main.getByRole('combobox', { name: status }).selectOption('42')
    await main.getByRole('button', { name: save, exact: true }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel(resolution + ' *')).toBeVisible()
    await dialog.getByRole('button', { name: save, exact: true }).click()
    await expect(dialog.getByLabel(comment + ' *')).toHaveAttribute('aria-invalid', 'true')
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect(await dialog.evaluate(d => Math.max(d.scrollWidth - d.clientWidth, ...[...d.querySelectorAll('div')]
      .filter(e => getComputedStyle(e).overflowY === 'auto').map(e => e.scrollWidth - e.clientWidth)))).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
