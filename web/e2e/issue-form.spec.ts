import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const form = (page: Page) => page.getByRole('dialog', { name: 'Create issue' })
/** Opens the form on an issue's page, so its project is suggested. */
async function start(page: Page) {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}`)
  await page.getByRole('heading', { name: 'It breaks' }).waitFor()
  await page.getByRole('button', { name: 'Create issue' }).click()
  await expect(form(page).getByLabel('Project')).toBeFocused()
  await expect(form(page).getByLabel('Project').locator('option:checked')).toHaveText(`Demo shop (${key.split('-')[0]})`)
  await expect(form(page).getByLabel('Priority').locator('option:checked')).toHaveText('Medium')
  return key
}

test('creates an issue and opens it', async ({ page }) => {
  const key = await start(page)
  const dialog = form(page)
  await dialog.getByLabel('Type').selectOption({ label: 'Story' })
  await dialog.getByLabel('Summary').fill('Save a basket')
  await dialog.getByRole('textbox', { name: 'Description' }).pressSequentially('For **later**')
  await dialog.getByLabel('Assignee').selectOption({ label: 'Ada Bello' })
  await dialog.getByLabel('Labels').fill('shop basket')
  await dialog.getByLabel('Due date').fill('2027-01-31')
  await dialog.getByRole('button', { name: 'Create', exact: true }).click()

  await expect(page).toHaveURL(`/browse/${key.replace('-1', '-2')}`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Save a basket')
  await expect(dialog).toBeHidden()
  await expect(page.locator('article strong')).toHaveText('later')
  for (const [field, value] of [['Type', 'Story'], ['Assignee', 'Ada Bello'], ['Priority', 'Medium'], ['Labels', 'shopbasket'], ['Due date', 'Jan 31, 2027']] as const) {
    await expect(page.getByRole('button', { name: `Edit: ${field}` })).toContainText(value)
  }
})

test('mistakes are shown at their field, and a refusal keeps what was typed', async ({ page }) => {
  await start(page)
  const dialog = form(page)
  const summary = dialog.getByLabel('Summary')
  const create = dialog.getByRole('button', { name: 'Create', exact: true })
  await create.click()
  await expect(summary).toBeFocused()
  await expect(summary).toHaveAccessibleDescription('Enter a summary.')

  await summary.fill('Something')
  await page.route('**/rest/api/3/issue', (route) => route.fulfill({ status: 400, json: { errorMessages: [], errors: { labels: 'No.' } } }))
  await create.click()
  await expect(dialog.getByLabel('Labels')).toBeFocused()
  await expect(dialog.getByLabel('Labels')).toHaveAccessibleDescription(/can’t be used/)
  await page.unroute('**/rest/api/3/issue')
  await page.route('**/rest/api/3/issue', (route) => route.abort())
  await create.click()
  await expect(dialog.getByText('This could not be saved. Try again.')).toBeVisible()
  await expect(summary).toHaveValue('Something')
})

test('asks before unsaved changes are lost', async ({ page }) => {
  await start(page)
  const dialog = form(page)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()

  await page.getByRole('button', { name: 'Create issue' }).click()
  await dialog.getByLabel('Summary').fill('Half done')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await dialog.getByRole('button', { name: 'Keep editing' }).click()
  await expect(dialog.getByLabel('Summary')).toHaveValue('Half done')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await dialog.getByRole('button', { name: 'Discard' }).click()
  await expect(dialog).toBeHidden()

  // The same for a value that is edited on the page.
  await page.getByRole('button', { name: 'Edit: Summary' }).click()
  await page.getByLabel('Summary').fill('Half done')
  const question = page.getByRole('dialog', { name: 'Discard your changes?' })
  await page.getByRole('link', { name: 'GIDORA' }).click()
  await question.getByRole('button', { name: 'Keep editing' }).click()
  await expect(page.getByLabel('Summary')).toHaveValue('Half done')
  await page.getByRole('link', { name: 'GIDORA' }).click()
  await question.getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL('/')
  await expect(question).toBeHidden()
})

test('edits all fields together, and sends only what changed', async ({ page }) => {
  const key = await newIssue(page.request, { labels: ['old'] })
  await open(page, `/browse/${key}`)
  await page.getByRole('button', { name: 'Edit all' }).click()
  const dialog = page.getByRole('dialog', { name: `Edit ${key}` })
  await dialog.getByLabel('Summary').fill('It breaks twice')
  await dialog.getByLabel('Labels').fill('new')
  const sent = page.waitForRequest((r) => r.method() === 'PUT')
  await dialog.getByRole('button', { name: 'Save' }).click()
  expect((await sent).postDataJSON()).toEqual({ fields: { summary: 'It breaks twice', labels: ['new'] } })
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('It breaks twice')
})

test('the editor’s tools work by keyboard', async ({ page }) => {
  await start(page)
  const dialog = form(page)
  const text = dialog.getByRole('textbox', { name: 'Description' })
  await text.pressSequentially('page')
  await page.keyboard.press('ControlOrMeta+a')
  await dialog.getByRole('button', { name: 'Bold' }).focus()
  for (let i = 0; i < 4; i++) await page.keyboard.press('ArrowRight')
  await expect(dialog.getByRole('button', { name: 'Link' })).toBeFocused()
  await page.keyboard.press('Enter')
  const address = dialog.getByLabel('Address')
  await expect(address).toBeFocused()
  await address.fill('nothing')
  await page.keyboard.press('Enter')
  await expect(address).toHaveAccessibleDescription(/Enter an address/)
  await address.fill('example.com')
  await page.keyboard.press('Enter')
  await expect(text.locator('a')).toHaveAttribute('href', 'https://example.com')
  await expect(text).toBeFocused()
  await dialog.getByLabel('Text style').selectOption({ label: 'Heading 2' })
  await expect(text.getByRole('heading', { name: 'page' })).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the issue form in ${locale}, ${theme}: fits, lines up and passes accessibility checks`, async ({ page }) => {
    const key = await newIssue(page.request)
    await open(page, `/browse/${key}`, locale, theme)
    await page.locator('article').waitFor()
    await page.locator('header').getByRole('button', { name: { en: 'Create issue', de: 'Vorgang erstellen', he: 'יצירת משימה' }[locale] }).click()
    const dialog = page.locator('dialog[open]')
    await expect(dialog.locator('select').first()).not.toHaveValue('')
    await dialog.locator('[role=textbox]').pressSequentially('Datenschutzgrundverordnung'.repeat(6))
    // The link row, the one place in the form with a button beside an input.
    await dialog.locator('[role=toolbar] button').nth(4).click()
    const input = (await dialog.locator('[inputmode=url]').boundingBox())!
    const button = (await dialog.locator('[inputmode=url]').locator('xpath=ancestor::*[@data-form-row]').getByRole('button').first().boundingBox())!
    if (button.x > input.x + input.width || button.x + button.width < input.x) expect(Math.abs(button.y - input.y)).toBeLessThanOrEqual(1)
    expect(await dialog.evaluate((d) => Math.max(d.scrollWidth - d.clientWidth, ...[...d.querySelectorAll('div')].filter((e) => getComputedStyle(e).overflowY === 'auto').map((e) => e.scrollWidth - e.clientWidth)))).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
