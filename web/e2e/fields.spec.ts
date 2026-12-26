import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

test('manage a choice field and confirm removal with the issue count', async ({ page }) => {
  const name = crypto.randomUUID()
  await open(page, '/account')
  await page.getByRole('link', { name: 'Custom fields' }).click()
  const dialog = page.getByRole('dialog')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const submit = (name: string) => dialog.getByRole('button', { name, exact: true }).click()
  await button('Add field').click()
  await dialog.getByLabel('Name').fill(name)
  await dialog.getByLabel('Type').selectOption({ label: 'Single choice' })
  await submit('Add field')
  const field = page.getByRole('listitem').filter({ hasText: name })
  await field.getByRole('button', { name: 'Edit field' }).click()
  await dialog.getByLabel('Description').fill('Which color?')
  await submit('Save')
  await expect(field).toContainText('Which color?')
  await field.getByRole('link', { name: 'Choices' }).click()
  await expect(page).toHaveURL(/\/fields\/customfield_\d+$/)
  const id = new URL(page.url()).pathname.split('/').pop()!
  for (const value of ['Red', 'Blue', 'RED']) {
    await button('Add choice').click()
    await dialog.getByLabel('Name').fill(value)
    await submit('Add choice')
    if (value !== 'RED') await expect(dialog).toBeHidden()
  }
  await expect(dialog.getByRole('alert').filter({ hasText: 'already' })).toBeVisible()
  await submit('Cancel')
  await dialog.getByRole('button', { name: 'Discard', exact: true }).click()
  const rows = page.locator('main ol li')
  await button('Move up').press('Enter')
  await expect(rows.first()).toContainText('Blue')
  await button('Move down').click()
  await expect(rows.first()).toContainText('Red')
  await rows.last().getByRole('button', { name: 'Rename' }).click()
  await dialog.getByLabel('Name').fill('Green')
  await submit('Rename')
  await expect(rows.last()).toContainText('Green')
  await rows.last().getByRole('button', { name: 'Delete' }).click()
  await submit('Delete')
  await expect(rows).toHaveCount(1)
  await newIssue(page.request, { [id]: { value: 'Red' } })
  await rows.first().getByRole('button', { name: 'Delete' }).click()
  await submit('Delete')
  await expect(dialog).toContainText('in use')
  await submit('Disable')
  await rows.first().getByRole('button', { name: 'Enable' }).click()
  await expect(rows.first().getByRole('button', { name: 'Disable' })).toBeVisible()
  await page.getByRole('link', { name: 'Custom fields' }).click()
  for (const action of ['Move to trash', 'Restore', 'Move to trash', 'Delete permanently']) {
    await field.getByRole('button', { name: action }).click()
    if (action !== 'Restore') await expect(dialog).toContainText('projects you can see: 1')
    if (action === 'Delete permanently') {
      await submit(action)
      await expect(dialog.getByRole('textbox')).toHaveAttribute('aria-invalid', 'true')
      await dialog.getByRole('textbox').fill(name)
    }
    await submit(action)
    await expect(dialog).toBeHidden()
  }
  await expect(field).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`field pages fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    const name = crypto.randomUUID() + 'א'.repeat(120)
    const { id } = await (await page.request.post('/rest/api/3/field', {
      data: { name, type: 'com.atlassian.jira.plugin.system.customfieldtypes:multiselect' },
    })).json()
    await page.request.post(`/rest/api/3/field/${id}/context/${id.split('_')[1]}/option`, { data: { options: [{ value: name }] } })
    for (const path of ['/fields', '/fields/' + id]) {
      await open(page, path, locale, theme)
      await expect(page.locator('main li').filter({ hasText: name })).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await page.request.post('/rest/api/3/field/' + id + '/trash')
    await page.request.delete('/rest/api/3/field/' + id)
  })
}

test('field administration is hidden from ordinary members', async ({ page }) => {
  await page.route('**/rest/gidora/1/session', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), administrator: false } })
  })
  await open(page, '/account')
  await expect(page.getByRole('link', { name: 'Custom fields' })).toHaveCount(0)
  for (const path of ['/fields', '/fields/customfield_10001']) {
    await open(page, path)
    await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible()
  }
})

test('a failed count blocks removal until retry', async ({ page }) => {
  const name = crypto.randomUUID()
  const { id } = await (await page.request.post('/rest/api/3/field', {
    data: { name, type: 'com.atlassian.jira.plugin.system.customfieldtypes:float' },
  })).json()
  await page.route('**/field/' + id + '/usage', (route) => route.abort(), { times: 1 })
  await open(page, '/fields')
  await page.getByRole('listitem').filter({ hasText: name }).getByRole('button', { name: 'Move to trash' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('button', { name: 'Move to trash' })).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Try again' }).click()
  await expect(dialog).toContainText('projects you can see: 0')
  await dialog.getByRole('button', { name: 'Move to trash' }).click()
  await expect(dialog).toBeHidden()
  await page.request.delete('/rest/api/3/field/' + id)
})

test('a choice can move across the page boundary', async ({ page }) => {
  const { id } = await (await page.request.post('/rest/api/3/field', {
    data: { name: crypto.randomUUID(), type: 'com.atlassian.jira.plugin.system.customfieldtypes:select' },
  })).json()
  const options = Array.from({ length: 101 }, (_, n) => ({ value: 'Color ' + n }))
  const path = `/rest/api/3/field/${id}/context/${id.split('_')[1]}/option`
  expect((await page.request.post(path, { data: { options } })).ok()).toBeTruthy()
  await open(page, '/fields/' + id)
  const rows = page.locator('main ol li')
  await expect(rows).toHaveCount(101)
  await rows.last().getByRole('button', { name: 'Move up' }).click()
  await expect(rows.nth(99)).toContainText('Color 100')
  await expect(rows.last()).toContainText('Color 99')
  await page.request.post('/rest/api/3/field/' + id + '/trash')
  await page.request.delete('/rest/api/3/field/' + id)
})
