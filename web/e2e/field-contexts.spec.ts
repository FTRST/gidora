import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext } from '@playwright/test'
import { newIssue, open } from './helpers'

/** A field with the choices Red and Blue, and an issue in each of two projects. */
async function start(request: APIRequestContext, name: string, choices = ['Red', 'Blue']) {
  const made = await request.post('/rest/api/3/field', { data: { name, type: 'com.atlassian.jira.plugin.system.customfieldtypes:select' } })
  expect(made.status()).toBe(201)
  const { id } = await made.json() as { id: string }
  await request.post(`/rest/api/3/field/${id}/context/${id.split('_')[1]}/option`, { data: { options: choices.map((value) => ({ value })) } })
  const issues = [await newIssue(request, { [id]: { value: choices[0] } }), await newIssue(request)] as const
  return { id, own: issues[0], other: issues[1], projects: issues.map((key) => key.split('-')[0]!) as [string, string] }
}
const remove = async (request: APIRequestContext, id: string) => {
  await request.post(`/rest/api/3/field/${id}/trash`)
  await request.delete('/rest/api/3/field/' + id)
}

test('gives one project other choices and a default value, and keeps an old value', async ({ page }) => {
  const name = 'Shade ' + crypto.randomUUID().slice(0, 8)
  const { id, own, other, projects } = await start(page.request, name)
  try {
    await open(page, '/fields')
    const field = page.locator('main li').filter({ hasText: name })
    await field.getByRole('link', { name: 'Projects and default value' }).click()
    const rows = page.locator('main li')
    await expect(rows).toHaveCount(1)
    await expect(rows).toContainText('Projects: All projects')
    await expect(rows.getByRole('button', { name: 'Delete' })).toHaveCount(0)

    const dialog = page.getByRole('dialog')
    const save = dialog.getByRole('button', { name: 'Save', exact: true })
    const project = dialog.getByRole('checkbox', { name: new RegExp(`\\(${projects[0]}\\)`) })
    await page.getByRole('button', { name: 'Add different settings' }).click()
    await expect(dialog).toContainText('once these settings have choices')
    await dialog.getByLabel('Name').fill('Workshop')
    await save.click()
    await expect(dialog.getByRole('alert').filter({ hasText: 'at least one project' })).toBeVisible()
    await expect(dialog.getByRole('checkbox').first()).toBeFocused()
    await project.check()
    await save.click()
    await expect(dialog).toBeHidden()
    const mine = rows.filter({ hasText: 'Workshop' })
    await expect(mine).toContainText(projects[0])
    await expect(rows.first()).toContainText('Projects: All other projects')

    await mine.getByRole('link', { name: 'Choices' }).click()
    await expect(page.locator('main')).toContainText('Workshop')
    for (const value of ['Green', 'Yellow']) {
      await page.getByRole('button', { name: 'Add choice' }).click()
      await dialog.getByLabel('Name').fill(value)
      await dialog.getByRole('button', { name: 'Add choice' }).click()
      await expect(dialog).toBeHidden()
    }
    await page.getByRole('link', { name: 'Projects and default value' }).click()
    await mine.getByRole('button', { name: 'Edit settings' }).click()
    await expect(project).toBeChecked()
    await dialog.getByLabel('Default value').selectOption({ label: '\u2068Yellow\u2069' })
    await save.click()
    await expect(mine).toContainText('Yellow')

    // The old choice stays, although nobody can choose it any more.
    await open(page, '/browse/' + own)
    const value = page.getByRole('button', { name: 'Edit: ' + name })
    await expect(value).toContainText('Red')
    await value.click()
    const editor = page.getByLabel(name, { exact: true })
    await expect(editor.locator('option')).toHaveText(['None', 'Red', 'Green', 'Yellow'])
    await expect(editor.locator('option', { hasText: 'Red' })).toBeDisabled()
    await page.keyboard.press('Escape')

    // Each project has its own form.
    await page.getByRole('button', { name: 'Create issue' }).click()
    await dialog.getByRole('button', { name: 'More fields' }).click()
    const choice = dialog.getByLabel(name, { exact: true })
    await expect(choice.locator('option')).toHaveText(['None', 'Green', 'Yellow'])
    await expect(choice.locator('option:checked')).toHaveText('Yellow')
    await choice.selectOption({ label: 'Green' })
    const choose = async (key: string) => {
      const list = dialog.getByLabel('Project', { exact: false }).first()
      await list.selectOption((await list.locator('option', { hasText: `(${key})` }).getAttribute('value'))!)
    }
    await choose(projects[1])
    await expect(choice.locator('option')).toHaveText(['None', 'Red', 'Blue'])
    await expect(choice.locator('option:checked')).toHaveText('None')
    await choose(projects[0])
    await expect(choice.locator('option:checked')).toHaveText('Yellow')
    await dialog.getByLabel('Summary').fill('With the default')
    await dialog.getByRole('button', { name: 'Create', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'With the default' })).toBeVisible()
    await expect(value).toContainText('Yellow')

    // Without its own settings, the project follows the others again.
    await open(page, `/fields/${id}/settings`)
    await mine.getByRole('button', { name: 'Delete' }).click()
    await expect(dialog).toContainText('settings for all other projects')
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click()
    await expect(rows).toHaveCount(1)

    // Limited to the other project, the field is gone here, but not its value.
    await rows.getByRole('button', { name: 'Edit settings' }).click()
    await dialog.getByLabel('Projects').selectOption({ label: 'Only some projects' })
    await dialog.getByRole('checkbox', { name: new RegExp(`\\(${projects[1]}\\)`) }).check()
    await save.click()
    await expect(rows).toContainText(projects[1])
    await open(page, '/browse/' + own)
    await page.getByRole('heading', { name: 'It breaks' }).waitFor()
    await expect(page.getByText(name)).toHaveCount(0)
    await open(page, `/fields/${id}/settings`)
    await rows.getByRole('button', { name: 'Edit settings' }).click()
    await dialog.getByLabel('Projects').selectOption({ label: 'All projects' })
    await save.click()
    await expect(rows).toContainText('All projects')
    await open(page, '/browse/' + own)
    await expect(value).toContainText('Red')
    await open(page, '/browse/' + other)
    await page.getByRole('heading', { name: 'It breaks' }).waitFor()
  } finally {
    await remove(page.request, id)
  }
})

test('shows failures beside the right field, and an unknown field', async ({ page }) => {
  const name = 'Shade ' + crypto.randomUUID().slice(0, 8)
  const { id, projects } = await start(page.request, name)
  try {
    await page.request.post(`/rest/gidora/1/field/${id}/context`, {
      data: { name: 'Workshop', projectIds: [(await (await page.request.get('/rest/api/3/project/' + projects[0])).json()).id], issueTypeIds: ['1'], defaultValue: '' },
    })
    await open(page, `/fields/${id}/settings`)
    await expect(page.locator('main li').filter({ hasText: 'Workshop' })).toContainText('Issue types: Task')
    await page.getByRole('button', { name: 'Add different settings' }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('checkbox', { name: new RegExp(`\\(${projects[0]}\\)`) })).toBeDisabled()
    await dialog.getByLabel('Name').fill('workshop')
    await dialog.getByRole('checkbox', { name: new RegExp(`\\(${projects[1]}\\)`) }).check()
    await dialog.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(dialog.getByLabel('Name')).toBeFocused()
    await expect(dialog.getByLabel('Name')).toHaveAccessibleDescription(/another name/)
    // With several settings, the list of fields has no choices of its own.
    await open(page, '/fields')
    await expect(page.locator('main li').filter({ hasText: name }).getByRole('link')).toHaveCount(1)
    await open(page, `/fields/${id}?context=1`)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Page not found')
    await page.route('**/rest/gidora/1/field/*/context', (r) => r.fulfill({ status: 500 }), { times: 1 })
    await open(page, `/fields/${id}/settings`)
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.locator('main li')).toHaveCount(2)
  } finally {
    await remove(page.request, id)
  }
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`field settings fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 800 })
    const long = crypto.randomUUID() + 'א'.repeat(100)
    const { id, projects } = await start(page.request, long, [long, 'Blue'])
    try {
      const { options: [option] } = await (await page.request.get(`/rest/api/3/field/${id}/context/${id.split('_')[1]}/option`)).json().then((x) => ({ options: x.values }))
      const all = `/rest/gidora/1/field/${id}/context`
      const { id: project } = await (await page.request.get('/rest/api/3/project/' + projects[0])).json()
      await page.request.put(`${all}/${id.split('_')[1]}`, { data: { name: long, projectIds: null, issueTypeIds: [], defaultValue: option.id } })
      await page.request.post(all, { data: { name: 'W'.repeat(100), projectIds: [project], issueTypeIds: ['1', '2'], defaultValue: '' } })
      const check = async () => {
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
      }
      await open(page, `/fields/${id}/settings`, locale, theme)
      const rows = page.locator('main li')
      await expect(rows).toHaveCount(2)
      await check()
      const dialog = page.getByRole('dialog')
      for (const n of [1, 0]) {
        await rows.nth(n).getByRole('button').first().click()
        await expect(dialog.getByRole('textbox').first()).toBeVisible()
        await check()
        await page.keyboard.press('Escape')
        await expect(dialog).toBeHidden()
      }
      await rows.last().getByRole('button').last().click()
      await expect(dialog).toBeVisible()
      await check()
    } finally {
      await remove(page.request, id)
    }
  })
}
