import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { newIssue, open } from './helpers'

const main = (page: Page) => page.getByRole('main')
const region = (page: Page, name: string) => page.getByRole('region', { name, exact: true })
const dialog = (page: Page) => page.getByRole('dialog')

/** Adds another issue to the project of the first and returns its key. */
async function add(page: Page, first: string, type: string, summary: string, parent?: string) {
  const fields = { project: { key: first.split('-')[0] }, issuetype: { name: type }, summary, ...(parent && { parent: { key: parent } }) }
  const reply = await page.request.post('/rest/api/3/issue', { data: { fields } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).key as string
}

test('choose an epic for an issue, and take it away', async ({ page }) => {
  const issue = await newIssue(page.request)
  await open(page, `/browse/${issue}`)
  const parent = dialog(page).getByLabel('Parent', { exact: true })
  await page.getByRole('button', { name: 'Choose a parent' }).click()
  await expect(dialog(page).getByText('This project has no epics yet.')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog(page)).toBeHidden()

  const epic = await add(page, issue, 'Epic', 'Online booking')
  await page.getByRole('button', { name: 'Choose a parent' }).click()
  await dialog(page).getByLabel('Find a parent by key or summary').fill('booking')
  await expect(parent.getByRole('option')).toHaveText(['None', `${epic} Online booking`])
  await parent.selectOption(epic)
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await expect(dialog(page)).toBeHidden()
  await main(page).getByRole('link', { name: `${epic} Online booking` }).click()
  await expect(page).toHaveURL(new RegExp(`/browse/${epic}`))
  await expect(region(page, 'Issues in this epic').getByRole('listitem')).toHaveText([new RegExp(`${issue} It breaks.*Bug.*To Do`)])

  await region(page, 'Issues in this epic').getByRole('link').click()
  await page.getByRole('button', { name: 'Change parent' }).click()
  await parent.selectOption('')
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await expect(dialog(page)).toBeHidden()
  await expect(page.getByRole('button', { name: 'Choose a parent' })).toBeFocused()
  await expect(main(page).getByRole('link', { name: 'Online booking' })).toHaveCount(0)
})

test('add a sub-task on the page of its issue', async ({ page }) => {
  const issue = await newIssue(page.request)
  await open(page, `/browse/${issue}`)
  await page.getByRole('button', { name: 'Add sub-task' }).click()
  const summary = dialog(page).getByLabel('Summary *')
  await dialog(page).getByRole('button', { name: 'Create', exact: true }).click()
  await expect(summary).toHaveAttribute('aria-invalid', 'true')
  await expect(summary).toBeFocused()
  await summary.fill('Order the parts')
  await dialog(page).getByRole('button', { name: 'Create', exact: true }).click()
  await expect(dialog(page)).toBeHidden()
  const list = region(page, 'Sub-tasks')
  await expect(list.getByRole('listitem')).toHaveText([/Order the parts.*Sub-task.*To Do/])
  await expect(list).toContainText('Finished: 0 of 1')
  await expect(page.getByRole('button', { name: 'Add sub-task' })).toBeFocused()

  await list.getByRole('link').click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Order the parts')
  await expect(main(page).getByRole('link', { name: `${issue} It breaks` })).toBeVisible()
  // It can go to another issue, but not be without one.
  await page.getByRole('button', { name: 'Change parent' }).click()
  await dialog(page).getByLabel('Parent *').selectOption('')
  await dialog(page).getByRole('button', { name: 'Save' }).click()
  await expect(dialog(page).getByText('Choose a parent. A sub-task can’t be without one.')).toBeVisible()
})

test('create a sub-task in the dialog for all issues', async ({ page }) => {
  const issue = await newIssue(page.request)
  await open(page, `/board?project=${issue.split('-')[0]}`)
  await page.getByRole('button', { name: 'Create issue' }).click()
  const type = dialog(page).getByLabel('Type')
  await expect(type.locator('option:checked')).not.toHaveText('Sub-task')
  await type.selectOption({ label: 'Sub-task' })
  await dialog(page).getByLabel('Summary *').fill('Order the parts')
  const parent = dialog(page).getByLabel('Parent *')
  await expect(parent).toBeVisible()
  const create = dialog(page).getByRole('button', { name: 'Create', exact: true })
  await create.click()
  await expect(parent).toHaveAttribute('aria-invalid', 'true')
  await parent.selectOption(issue)
  await create.click()
  await expect(dialog(page)).toBeHidden()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Order the parts')
  await expect(main(page).getByRole('link', { name: `${issue} It breaks` })).toBeVisible()
  await page.goto(`/board?project=${issue.split('-')[0]}`)
  const card = main(page).getByRole('link', { name: /Order the parts/ })
  await expect(card).toContainText(new RegExp(`Parent\\s*${issue}`))
})

test('cards show their epic, and the backlog has no sub-tasks', async ({ page }) => {
  const issue = await newIssue(page.request)
  const epic = await add(page, issue, 'Epic', 'Online booking')
  const story = await add(page, issue, 'Story', 'Choose a day', epic)
  await add(page, issue, 'Sub-task', 'Draw a calendar', story)
  const project = issue.split('-')[0]
  await open(page, `/board?project=${project}`)
  await expect(main(page).getByRole('link', { name: /Choose a day/ })).toContainText(/Parent\s*Online booking/)
  await expect(main(page).getByRole('link', { name: /Draw a calendar/ })).toContainText(new RegExp(`Parent\\s*${story}`))
  const { id } = (await (await page.request.get(`/rest/agile/1.0/board?projectKeyOrId=${project}`)).json()).values[0]
  expect((await page.request.post(`/rest/agile/1.0/backlog/${id}/issue`, { data: { issues: [story] } })).status()).toBe(204)
  await page.goto(`/backlog?project=${project}`)
  await expect(main(page).getByRole('link', { name: /Choose a day/ })).toContainText(/Parent\s*Online booking/)
  await expect(main(page).getByRole('link', { name: /Draw a calendar/ })).toHaveCount(0)
})

test('the type of an issue with sub-tasks keeps its level', async ({ page }) => {
  const issue = await newIssue(page.request)
  await add(page, issue, 'Sub-task', 'Order the parts', issue)
  await open(page, `/browse/${issue}`)
  await page.getByRole('button', { name: 'Edit: Type' }).click()
  await page.getByLabel('Type').selectOption({ label: 'Epic' })
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('This type doesn’t fit.')).toBeVisible()
})

for (const [locale, theme, text] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test('parents and sub-tasks fit and are accessible in ' + locale, async ({ page }) => {
    const long = 'Donaudampfschifffahrtsgesellschaftskapitänsmütze'
    const issue = await newIssue(page.request)
    const epic = await add(page, issue, 'Epic', long)
    const story = await add(page, issue, 'Story', long, epic)
    await add(page, issue, 'Sub-task', long, story)
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, `/browse/${story}`, locale, theme)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await expect(region(page, text['parent.subtasks']).getByRole('listitem')).toHaveCount(1)
    await fits()
    await page.getByRole('button', { name: text['parent.change'] }).click()
    await expect(dialog(page).getByLabel(text['parent.title'], { exact: true })).toHaveValue(epic)
    await fits()
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: text['parent.addSubtask'] }).click()
    await expect(dialog(page).getByRole('textbox')).toBeVisible()
    await fits()
    await page.goto(`/browse/${epic}`)
    await expect(region(page, text['parent.inEpic']).getByRole('listitem')).toHaveCount(1)
    await fits()
    await page.goto(`/board?project=${issue.split('-')[0]}`)
    await expect(main(page).getByRole('link', { name: long }).first()).toBeVisible()
    await fits()
  })
}
