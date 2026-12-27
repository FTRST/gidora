import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { doc, newIssue, open, paragraph } from './helpers'

const edit = (page: Page, field: string) => page.getByRole('button', { name: `Edit: ${field}` })
const save = (page: Page) => page.getByRole('button', { name: 'Save' }).click()

test('shows an issue, and saves each field where it stands', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('It breaks')
  await expect(page).toHaveTitle(`${key} It breaks · Gidora`)

  await edit(page, 'Summary').click()
  await expect(page.getByLabel('Summary')).toBeFocused()
  await page.getByLabel('Summary').fill('It breaks on phones')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('It breaks on phones')
  await expect(edit(page, 'Summary')).toBeFocused()

  await edit(page, 'Assignee').click()
  await page.getByLabel('Assignee', { exact: true }).selectOption({ label: 'Ada Bello' })
  await save(page)
  await expect(edit(page, 'Assignee')).toContainText('Ada Bello')
  await edit(page, 'Priority').click()
  await page.getByLabel('Priority').selectOption({ label: 'Highest' })
  await save(page)
  await expect(edit(page, 'Priority')).toContainText('Highest')
  await edit(page, 'Type').click()
  await page.getByLabel('Type').selectOption({ label: 'Story' })
  await save(page)
  await expect(edit(page, 'Type')).toContainText('Story')
  await edit(page, 'Labels').click()
  await page.getByLabel('Labels').fill('shop  phone')
  await save(page)
  await expect(edit(page, 'Labels')).toContainText('shopphone')
  await edit(page, 'Due date').click()
  await page.getByLabel('Due date').fill('2027-01-31')
  await save(page)
  await expect(edit(page, 'Due date')).toContainText('Jan 31, 2027')

  await page.reload()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('It breaks on phones')
  for (const [field, value] of [['Assignee', 'Ada Bello'], ['Priority', 'Highest'], ['Type', 'Story'], ['Labels', 'shopphone'], ['Due date', 'Jan 31, 2027']] as const) {
    await expect(edit(page, field)).toContainText(value)
  }
  await edit(page, 'Assignee').click()
  await page.getByLabel('Assignee', { exact: true }).selectOption({ label: 'Nobody' })
  await save(page)
  await expect(edit(page, 'Assignee')).toContainText('Nobody')
})

test('a description is written with formatting', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}`)
  await edit(page, 'Description').click()
  const box = page.getByRole('textbox', { name: 'Description' })
  await expect(box).toBeFocused()
  await box.pressSequentially('It is **very** broken: ')
  await page.getByRole('button', { name: 'Italic' }).click()
  await box.pressSequentially('often')
  await page.keyboard.press('Enter')
  await box.pressSequentially('- one')
  await page.keyboard.press('Enter')
  await box.pressSequentially('two')
  await page.keyboard.press('Escape')
  await expect(box).toContainText('very')
  await save(page)
  await expect(box).toHaveCount(0)
  const article = page.locator('article')
  await expect(article.locator('strong')).toHaveText('very')
  await expect(article.locator('em')).toHaveText('often')
  await expect(article.getByRole('listitem')).toHaveText(['one', 'two'])

  await edit(page, 'Description').click()
  await box.press('ControlOrMeta+a')
  await page.keyboard.press('Delete')
  await save(page)
  await expect(article.locator('strong')).toHaveCount(0)
})

test('editing keeps content that can’t be shown', async ({ page }) => {
  const table = { type: 'table', attrs: { layout: 'wide' }, content: [] }
  const key = await newIssue(page.request, { description: doc(paragraph('Before'), table) })
  await open(page, `/browse/${key}`)
  await expect(page.getByText('This content can’t be shown here yet.')).toBeVisible()
  await edit(page, 'Description').click()
  const box = page.getByRole('textbox', { name: 'Description' })
  await box.getByText('Before').click()
  await page.keyboard.press('End')
  await box.pressSequentially(' and after')
  await save(page)
  await expect(page.getByText('Before and after')).toBeVisible()
  await expect(box).toHaveCount(0)
  const { fields } = await (await page.request.get(`/rest/api/3/issue/${key}`)).json()
  expect(fields.description).toEqual(doc(paragraph('Before and after'), table))
})

test('mistakes and failures keep what was typed', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}`)
  await edit(page, 'Summary').click()
  const box = page.getByLabel('Summary')
  await box.fill(' ')
  await save(page)
  await expect(box).toHaveAccessibleDescription('Enter a summary.')

  await page.route('**/rest/api/3/issue/*', (route) => (route.request().method() === 'PUT' ? route.abort() : route.continue()))
  await box.fill('Not saved')
  await save(page)
  await expect(box).toHaveAccessibleDescription(/could not be saved/)
  await expect(box).toHaveValue('Not saved')
  await page.unroute('**/rest/api/3/issue/*')
  await save(page)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Not saved')

  await edit(page, 'Summary').click()
  await box.fill('Given up')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Not saved')
  await expect(edit(page, 'Summary')).toBeFocused()
})

test('a missing issue and a failed load say so', async ({ page }) => {
  await open(page, '/browse/NOTHERE-1')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Issue not found')

  const key = await newIssue(page.request)
  await page.route(`**/rest/api/3/issue/${key}`, (route) => route.abort())
  await page.goto(`/browse/${key}`)
  await expect(page.getByText('Something went wrong')).toBeVisible()
  await page.unroute(`**/rest/api/3/issue/${key}`)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('It breaks')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the issue page in ${locale}, ${theme}: fits the window and passes accessibility checks`, async ({ page }) => {
    const long = 'Datenschutzgrundverordnungskonforme'.repeat(4)
    const key = await newIssue(page.request, {
      summary: long,
      labels: [long, 'עברית'],
      description: doc(paragraph(long), { type: 'codeBlock', content: [{ type: 'text', text: long.repeat(3) }] }, { type: 'table', content: [] }),
    })
    await open(page, `/browse/${key}`, locale, theme)
    await expect(page.getByRole('heading', { level: 1 })).toHaveText(long)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await fits()
    for (const button of await page.locator('[data-edit]').all()) expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44)
    await page.locator('.issue-first [data-edit]').first().click()
    await expect(page.locator('.issue-first select')).toBeFocused()
    await fits()
  })
}
