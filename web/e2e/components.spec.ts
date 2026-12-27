import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { createMockServer } from '../mock/server'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { answerWith, newIssue, open } from './helpers'

const main = (page: Page) => page.getByRole('main')
const dialog = (page: Page) => page.getByRole('dialog')
const item = (page: Page, name: string) => main(page).getByRole('listitem').filter({ has: page.getByRole('heading', { name, exact: true }) })
const field = (page: Page) => page.getByRole('button', { name: 'Edit: Components' })
const projectOf = (issue: string) => issue.split('-')[0]!

/** Adds a component and returns its ID. */
async function add(request: APIRequestContext, project: string, name: string, more: object = {}) {
  const reply = await request.post('/rest/api/3/component', { data: { project, name, ...more } })
  expect(reply.status(), await reply.text()).toBe(201)
  return (await reply.json()).id as string
}
const have = async (request: APIRequestContext, issue: string, ...ids: string[]) =>
  expect((await request.put('/rest/api/3/issue/' + issue, { data: { fields: { components: ids.map((id) => ({ id })) } } })).status()).toBe(204)

test('add, change and delete components', async ({ page }) => {
  const issue = await newIssue(page.request)
  const project = projectOf(issue)
  await open(page, `/projects/${project}`)
  await main(page).getByRole('link', { name: 'Components' }).click()
  await expect(main(page).getByText('No components yet')).toBeVisible()

  await page.getByRole('button', { name: 'Add component' }).click()
  const name = dialog(page).getByLabel('Name *')
  const save = dialog(page).getByRole('button', { name: 'Save' })
  await save.click()
  await expect(name).toHaveAttribute('aria-invalid', 'true')
  await expect(name).toBeFocused()
  await name.fill('Shop')
  await dialog(page).getByLabel('Description').fill('What people see')
  await dialog(page).getByLabel('New issues go to').selectOption({ label: 'The component’s lead' })
  await save.click()
  const lead = dialog(page).getByLabel('Component lead')
  await expect(lead).toHaveAccessibleDescription(/Choose who leads the component/)
  await lead.selectOption({ label: 'Ada Bello' })
  await save.click()
  await expect(dialog(page)).toBeHidden()
  await expect(item(page, 'Shop')).toContainText('What people see')
  await expect(item(page, 'Shop')).toContainText(/Component lead\s*Ada Bello/)

  await page.getByRole('button', { name: 'Add component' }).click()
  await name.fill('shop')
  await save.click()
  await expect(name).toHaveAccessibleDescription(/has this name/)
  await name.fill('Cart')
  await save.click()
  await expect(dialog(page)).toBeHidden()

  await item(page, 'Cart').getByRole('button', { name: 'Edit component' }).click()
  await name.fill('Basket')
  await save.click()
  await expect(dialog(page)).toBeHidden()
  await expect(item(page, 'Basket')).toBeVisible()
  await expect(item(page, 'Cart')).toHaveCount(0)

  // The issues of a deleted component get another one.
  const { id } = (await (await page.request.get(`/rest/api/3/project/${project}/components`)).json()).find((c: { name: string }) => c.name === 'Shop')
  await have(page.request, issue, id)
  await page.reload()
  await expect(item(page, 'Shop').getByRole('link', { name: 'Issues: 1' })).toBeVisible()
  await item(page, 'Shop').getByRole('button', { name: 'Delete' }).click()
  await expect(dialog(page)).toContainText('Issues with this component that you can see: 1')
  await dialog(page).getByLabel('Give the issues another component').selectOption({ label: 'Basket' })
  await dialog(page).getByRole('button', { name: 'Delete' }).click()
  await expect(dialog(page)).toBeHidden()
  await expect(item(page, 'Shop')).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
  await item(page, 'Basket').getByRole('link', { name: 'Issues: 1' }).click()
  await expect(main(page).getByRole('link', { name: issue }).first()).toBeVisible()
})

test('a component gives a new issue to its lead', async ({ page }) => {
  const project = projectOf(await newIssue(page.request))
  const me = (await (await page.request.get('/rest/api/3/myself')).json()).accountId
  await add(page.request, project, 'Shop', { assigneeType: 'COMPONENT_LEAD', leadAccountId: me })
  await add(page.request, project, 'Cart')
  await open(page, `/board?project=${project}`)
  await page.getByRole('button', { name: 'Create issue' }).click()
  await dialog(page).getByLabel('Summary *').fill('A new window')
  const components = dialog(page).getByLabel('Components', { exact: true })
  await components.selectOption({ label: 'Cart' })
  await components.selectOption({ label: 'Shop' })
  await dialog(page).getByRole('button', { name: 'Remove Cart' }).click()
  await dialog(page).getByRole('button', { name: 'Create', exact: true }).click()
  await expect(dialog(page)).toBeHidden()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('A new window')
  await expect(field(page).locator('..')).toContainText('Shop')
  await expect(field(page).locator('..')).not.toContainText('Cart')
  await expect(page.getByRole('button', { name: 'Edit: Assignee' }).locator('..')).toContainText('Ada Bello')
})

test('change the components of an issue, and read it in the history', async ({ page }) => {
  const issue = await newIssue(page.request)
  await open(page, `/browse/${issue}`)
  // A project without components doesn't have the field.
  await expect(page.getByRole('button', { name: 'Edit: Labels' })).toBeVisible()
  await expect(field(page)).toHaveCount(0)
  await add(page.request, projectOf(issue), 'Shop')
  await page.reload()
  await field(page).click()
  await page.getByLabel('Components', { exact: true }).selectOption({ label: 'Shop' })
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(field(page).locator('..')).toContainText('Shop')
  await field(page).click()
  await page.getByRole('button', { name: 'Remove Shop' }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(field(page).locator('..')).toContainText('None')
  await page.getByRole('button', { name: 'History' }).click()
  await expect(main(page).getByRole('listitem').filter({ hasText: 'Components' })).toHaveCount(2)
})

test('a column shows components', async ({ page }) => {
  const issue = await newIssue(page.request)
  const [shop, cart] = [await add(page.request, projectOf(issue), 'Shop'), await add(page.request, projectOf(issue), 'Cart')]
  await have(page.request, issue, shop, cart)
  const reply = await page.request.post('/rest/api/3/filter', { data: { name: 'Parts of ' + issue, jql: `component = ${shop}` } })
  const { id } = await reply.json()
  expect((await page.request.put(`/rest/api/3/filter/${id}/columns`, { data: { columns: ['issuekey', 'components'] } })).status()).toBe(200)
  await open(page, `/search?filter=${id}`)
  await expect(main(page)).toContainText(issue)
  await expect(main(page)).toContainText(/Cart,? *Shop/)
})

test('members only read, and failures say so', async ({ page }) => {
  const server = createMockServer()
  const send = (method: string, path: string, body: object) => server(new Request('http://localhost' + path, { method, body: JSON.stringify(body) }))
  await send('POST', '/rest/api/3/component', { project: 'DEMO', name: 'Shop', assigneeType: 'COMPONENT_LEAD' })
  await send('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
  await answerWith(page, server)
  await open(page, '/projects/DEMO/components')
  await expect(item(page, 'Shop')).toContainText('The component has no lead')
  await expect(main(page).getByRole('button')).toHaveCount(0)

  await page.goto('/projects/NONE/components')
  await expect(page.getByText(en['project.notFoundText'])).toBeVisible()

  await page.route('**/project/DEMO/component?*', (route) => route.fulfill({ status: 500 }))
  await page.goto('/projects/DEMO/components')
  await expect(page.getByText(en['error.text'])).toBeVisible()
  await page.unroute('**/project/DEMO/component?*')
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(item(page, 'Shop')).toBeVisible()
})

for (const [locale, theme, text] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test('components fit and are accessible in ' + locale, async ({ page }) => {
    const long = 'Donaudampfschifffahrtsgesellschaftskapitänsmütze'
    const issue = await newIssue(page.request)
    const project = projectOf(issue)
    const id = await add(page.request, project, long, { description: long, assigneeType: 'COMPONENT_LEAD' })
    await add(page.request, project, 'חנות')
    await have(page.request, issue, id)
    await page.setViewportSize({ width: 320, height: 700 })
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await open(page, `/projects/${project}/components`, locale, theme)
    await expect(item(page, long)).toBeVisible()
    await fits()
    await item(page, long).getByRole('button', { name: text['component.edit'] }).click()
    await expect(dialog(page).getByLabel(text['project.name'] + ' *')).toHaveValue(long)
    await fits()
    await page.keyboard.press('Escape')
    await expect(dialog(page)).toBeHidden()
    await item(page, long).getByRole('button', { name: text['action.delete'] }).click()
    await expect(dialog(page).getByLabel(text['component.replacement'])).toBeVisible()
    await fits()
    await page.goto(`/browse/${issue}`)
    await expect(main(page).getByText(long)).toBeVisible()
    await fits()
    await main(page).getByText(long).locator('xpath=ancestor::*[.//button][1]').getByRole('button').click()
    await expect(page.getByLabel(text['issue.components'], { exact: true })).toBeVisible()
    await fits()
  })
}
