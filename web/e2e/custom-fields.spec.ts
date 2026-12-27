import { expect, test } from '@playwright/test'
import { checkPage, choose, clear, newIssue, open, searchOptions } from './helpers'

const path = '/rest/api/3/field'
const prefix = 'com.atlassian.jira.plugin.system.customfieldtypes:'

test('creates all eight kinds, edits one at a time and keeps the name at the time of the change', async ({ page }) => {
  const request = page.request
  const key = await newIssue(request)
  const names = ['Reference', 'Notes', 'Cost', 'Deadline', 'Colour', 'Tags', 'Contact', 'Reviewers'].map(n => n + ' ' + key)
  const ids: string[] = []
  try {
    for (const kind of ['textfield', 'textarea', 'float', 'datepicker', 'select', 'multiselect', 'userpicker', 'multiuserpicker']) {
      const reply = await request.post(path, { data: { name: names[ids.length], type: prefix + kind } })
      expect(reply.status()).toBe(201)
      const { id, schema } = await reply.json()
      ids.push(id)
      if (kind.endsWith('select')) {
        const options = [{ value: 'Red' }, { value: 'Blue' }]
        expect((await request.post(`${path}/${id}/context/${schema.customId}/option`, { data: { options } })).ok()).toBe(true)
      }
    }
    await open(page, '/browse/' + key)
    await page.getByRole('heading', { name: 'It breaks' }).waitFor()
    await page.getByRole('button', { name: 'Create issue' }).click()
    const dialog = page.getByRole('dialog')
    const more = dialog.getByRole('button', { name: 'More fields' })
    const field = (i: number) => dialog.getByLabel(names[i]!, { exact: true })
    await dialog.getByLabel('Summary').fill('With details')
    await expect(more).toHaveAttribute('aria-expanded', 'false')
    await more.click()
    await field(0).fill('Example')
    await dialog.getByRole('textbox', { name: names[1] }).pressSequentially('Some notes')
    await field(2).fill('1234567890123456')
    await field(3).fill('2028-02-29')
    await choose(field(4), 'Red')
    for (const label of ['Blue', 'Red']) await choose(field(5), label)
    await expect(dialog.getByRole('listitem')).toHaveText(['Blue', 'Red'])
    for (const i of [6, 7]) await choose(field(i), 'Ada Bello')
    await more.click()
    const create = dialog.getByRole('button', { name: 'Create', exact: true })
    await create.click()
    await expect(field(2)).toBeFocused()
    await expect(field(2)).toHaveAccessibleDescription(/15/)
    await field(2).fill('12345.6789012345')
    await more.click()
    await page.route('**/rest/api/3/issue', r => r.fulfill({ status: 400, json: { errors: { [ids[0]!]: 'Invalid' } } }), { times: 1 })
    await create.click()
    await expect(field(0)).toBeFocused()
    await expect(field(0)).toHaveValue('Example')
    await create.click()
    await expect(page.getByRole('heading', { name: 'With details' })).toBeVisible()
    const edit = (i: number) => page.getByRole('button', { name: 'Edit: ' + names[i] })
    await expect(edit(2)).toContainText('12,345.6789012345')
    await expect(edit(3)).toContainText('Feb 29, 2028')
    await expect(edit(5)).toContainText(/Blue.*Red/)
    await expect(page.getByText('Some notes')).toBeVisible()
    for (const i of [6, 7]) await expect(edit(i)).toContainText('Ada Bello')
    await edit(0).click()
    await page.getByLabel(names[0]!).fill('Revised')
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(edit(0)).toContainText('Revised')
    expect((await request.put(path + '/' + ids[0], { data: { name: 'Updated ' + key } })).ok()).toBe(true)
    await page.reload()
    await expect(page.getByRole('button', { name: 'Edit: Updated ' + key })).toBeVisible()
    await page.getByRole('tab', { name: 'History' }).click()
    await expect(page.locator('dt').getByText(names[0]!, { exact: true })).toBeVisible()

    await page.getByRole('button', { name: 'Edit all' }).click()
    await more.click()
    await field(2).fill('')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await dialog.getByRole('button', { name: 'Keep editing' }).click()
    const sent = page.waitForRequest(r => r.method() === 'PUT')
    await dialog.getByRole('button', { name: 'Save' }).click()
    expect((await sent).postDataJSON()).toEqual({ fields: { [ids[2]!]: null } })
    await expect(dialog).toBeHidden()
    await expect(edit(2)).toHaveCount(0)
  } finally {
    for (const id of ids) {
      await request.post(path + '/' + id + '/trash')
      await request.delete(path + '/' + id, { maxRedirects: 0 })
    }
  }
})

test('failed metadata leaves the issue usable and readers see old values without editors', async ({ page }) => {
  const key = await newIssue(page.request)
  await page.route('**/mypermissions*', r => r.fulfill({ json: { permissions: {} } }))
  await page.route('**/issue/' + key, async r => {
    const issue = await (await r.fetch()).json()
    issue.fields.customfield_90 = { id: '7', value: 'Old choice' }
    issue.properties.screen.push({ key: 'customfield_90', page: true, edit: true })
    await r.fulfill({ json: issue })
  })
  let calls = 0
  await page.route('**/editmeta', r => ++calls === 1 ? r.abort() : r.fulfill({ json: { fields: {
    customfield_90: { key: 'customfield_90', name: 'Old field', schema: { custom: prefix + 'select' }, allowedValues: [] },
  } } }))
  await open(page, '/browse/' + key)
  await expect(page.getByRole('heading', { name: 'It breaks' })).toBeVisible()
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText('Old choice')).toBeVisible()
  await expect(page.locator('[data-edit]')).toHaveCount(0)
  expect(calls).toBe(2)
})

test('former people and disabled choices can be removed but not added back', async ({ page }) => {
  const key = await newIssue(page.request)
  await page.route('**/issue/' + key, async r => {
    const issue = await (await r.fetch()).json()
    issue.fields.customfield_90 = { id: '7', value: 'Discontinued' }
    issue.fields.customfield_91 = [{ accountId: 'former', displayName: 'Mei Tanaka' }]
    issue.properties.screen.push({ key: 'customfield_90', page: true, edit: true }, { key: 'customfield_91', page: true, edit: true })
    await r.fulfill({ json: issue })
  })
  await page.route('**/editmeta', r => r.fulfill({ json: { fields: {
    customfield_90: { key: 'customfield_90', name: 'Colour', schema: { custom: prefix + 'select' }, allowedValues: [] },
    customfield_91: { key: 'customfield_91', name: 'Reviewers', schema: { custom: prefix + 'multiuserpicker' } },
  } } }))
  await open(page, '/browse/' + key)
  await page.getByRole('button', { name: 'Edit: Colour' }).click()
  const colour = page.getByRole('combobox', { name: 'Colour', exact: true })
  await expect(colour).toHaveValue('Discontinued')
  await colour.click()
  await expect(searchOptions(colour).filter({ hasText: 'Discontinued' })).toHaveAttribute('aria-disabled', 'true')
  await clear(colour)
  await colour.click()
  await expect(searchOptions(colour)).toHaveText(['None'])
  for (let n = 0; n < 2; n++) await colour.press('Escape') // the list, then the field
  await page.getByRole('button', { name: 'Edit: Reviewers' }).click()
  await page.getByRole('button', { name: 'Remove Mei Tanaka' }).click()
  const reviewers = page.getByRole('combobox', { name: 'Reviewers', exact: true })
  await expect(reviewers).toBeFocused()
  await reviewers.click()
  await expect(searchOptions(reviewers).filter({ hasText: 'Ada Bello' }).first()).toBeVisible()
  await expect(searchOptions(reviewers).and(page.locator('[data-value=former]'))).toHaveCount(0)
  await page.getByRole('link', { name: 'GIDORA' }).click()
  await expect(page.getByRole('dialog', { name: 'Discard your changes?' })).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`30 fields fit at 320px in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    const key = await newIssue(page.request)
    const fields = Array.from({ length: 30 }, (_, i) => ({
      key: 'customfield_' + i, name: 'עברית' + 'Datenschutz'.repeat(16) + i,
      schema: { custom: prefix + (i === 0 ? 'textarea' : 'textfield') },
    }))
    await page.route('**/issue/' + key, async r => {
      const issue = await (await r.fetch()).json()
      issue.properties.screen.push(...fields.map(f => ({ key: f.key, page: true, edit: true })))
      await r.fulfill({ json: issue })
    })
    let calls = 0
    await page.route('**/editmeta', async r => {
      calls++
      const meta = await (await r.fetch()).json()
      Object.assign(meta.fields, Object.fromEntries(fields.map(f => [f.key, f])))
      await r.fulfill({ json: meta })
    })
    await open(page, '/browse/' + key, locale, theme)
    const show = { en: 'Show empty fields', de: 'Leere Felder anzeigen', he: 'הצגת שדות ריקים' }[locale]
    await page.getByRole('button', { name: show }).click()
    await expect(page.getByRole('heading', { name: fields[0]!.name })).toBeVisible()
    await expect(page.getByText(fields[29]!.name, { exact: true })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    await checkPage(page)
    await page.getByRole('button', { name: { en: 'Edit all', de: 'Alles bearbeiten', he: 'עריכת כל השדות' }[locale] }).click()
    const dialog = page.getByRole('dialog')
    await dialog.locator('button[aria-expanded=false]').last().click()
    await expect(dialog.getByLabel(fields[29]!.name)).toBeVisible()
    expect(await dialog.evaluate(d => Math.max(d.scrollWidth - d.clientWidth, ...[...d.querySelectorAll('div')]
      .filter(e => getComputedStyle(e).overflowY === 'auto').map(e => e.scrollWidth - e.clientWidth)))).toBeLessThanOrEqual(0)
    await checkPage(page)
    expect(calls).toBe(1)
  })
}
