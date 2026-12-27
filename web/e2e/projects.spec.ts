import { expect, test } from '@playwright/test'
import { checkDialog, checkPage, newIssue, open } from './helpers'

const letters = () => Array.from({ length: 6 }, () => String.fromCharCode(65 + Math.floor(Math.random() * 26))).join('')

test('creates a project, finds it in the list and starts an issue in it', async ({ page }) => {
  const word = letters()
  await open(page, '/projects')
  await page.getByRole('button', { name: 'Create project' }).first().click()
  const dialog = page.getByRole('dialog', { name: 'Create project' })
  await dialog.getByLabel('Name').fill('Mobile Shop')
  await expect(dialog.getByLabel('Key')).toHaveValue('MS')
  await dialog.getByLabel('Key').fill('1')
  await dialog.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(dialog.getByLabel('Key')).toBeFocused()
  await expect(dialog.getByLabel('Key')).toHaveAccessibleDescription(/starting with a letter/)
  await dialog.getByLabel('Name').fill(`Shop ${word}`)
  await dialog.getByLabel('Key').fill(word.toLowerCase())
  await dialog.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(page).toHaveURL(`/projects/${word}`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(`Shop ${word}`)
  await expect(page).toHaveTitle(`Shop ${word} · Gidora`)

  await page.getByRole('button', { name: 'Create issue' }).click()
  await expect(page.getByRole('dialog', { name: 'Create issue' }).getByLabel('Project')).toHaveValue(`Shop ${word} (${word})`)
  await page.keyboard.press('Escape')

  await page.goto('/projects')
  await page.getByLabel('Find by name or key').fill(word.toLowerCase())
  await expect(page).toHaveURL(`/projects?q=${word.toLowerCase()}`)
  await expect(page.locator('main').getByRole('listitem')).toHaveCount(1)
  await page.reload()
  await page.locator('main').getByRole('link', { name: `Shop ${word}` }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(`Shop ${word}`)
})

test('settings are changed in one dialog, and links with the old key still work', async ({ page }) => {
  const issue = await newIssue(page.request)
  const before = issue.split('-')[0]!
  const after = letters()
  const taken = (await newIssue(page.request)).split('-')[0]!
  await open(page, `/projects/${before}`)
  const edit = page.getByRole('button', { name: 'Edit project' })
  const dialog = page.getByRole('dialog', { name: 'Edit project' })
  const save = dialog.getByRole('button', { name: 'Save' })
  await edit.click()
  await expect(dialog.getByLabel('Name')).toBeFocused()
  await dialog.getByLabel('Description').fill('One\nTwo')
  await save.click()
  await expect(dialog).toBeHidden()
  await expect(edit).toBeFocused()
  await expect(page.getByText('One Two')).toBeVisible()

  await edit.click()
  await dialog.getByLabel('Key').fill('1')
  await save.click()
  await expect(dialog.getByLabel('Key')).toBeFocused()
  await expect(dialog.getByLabel('Key')).toHaveAccessibleDescription(/starting with a letter/)
  await dialog.getByLabel('Key').fill(taken)
  await save.click()
  await expect(dialog.getByLabel('Key')).toHaveAccessibleDescription(/Another project/)
  await dialog.getByLabel('Key').fill(after)
  await save.click()
  await expect(page).toHaveURL(`/projects/${after}`)
  await expect(page.locator('main dl').first()).toContainText(after)
  await expect(page).toHaveTitle('Demo shop · Gidora')

  await page.goto(`/browse/${issue}`)
  await expect(page).toHaveURL(`/browse/${after}-1`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('It breaks')
  await expect(page).toHaveTitle(`${after}-1 It breaks · Gidora`)
  await page.goto(`/projects/${before}`)
  await expect(page).toHaveURL(`/projects/${after}`)

  // Nobody else can take the old key.
  const reply = await page.request.post('/rest/api/3/project', { data: { key: before, name: 'Other' } })
  expect(reply.status()).toBe(400)
})

test('members can read the settings but not change them', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  await page.route('**/rest/gidora/1/session', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...(await response.json()), administrator: false } })
  })
  await page.route('**/rest/api/3/mypermissions*', (route) => route.fulfill({ json: { permissions: { ADMINISTER_PROJECTS: { havePermission: false } } } }))
  await page.route('**/rest/gidora/1/project/*/member*', async (route) => {
    const response = await route.fetch()
    await route.fulfill({ response, json: (await response.json()).map((u: object) => ({ ...u, role: 'Member' })) })
  })
  await open(page, `/projects/${key}`)
  await expect(page.getByText(/Ada Bello · Member/)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Edit project' })).toHaveCount(0)
  await page.goto('/projects')
  await expect(page.locator('main').getByRole('listitem').first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Create project' })).toHaveCount(0)
})

test('an empty search, a missing project and a failure say so', async ({ page }) => {
  await open(page, '/projects?q=nothing-has-this-name')
  await expect(page.getByText('No project matches')).toBeVisible()
  await page.goto('/projects/NOTHERE')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Project not found')
  await page.route('**/rest/api/3/project/search*', (route) => route.abort())
  await page.goto('/projects')
  await expect(page.getByText('Something went wrong')).toBeVisible()
  await page.unroute('**/rest/api/3/project/search*')
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText('Something went wrong')).toBeHidden()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the project pages in ${locale}, ${theme}: fit the window and pass accessibility checks`, async ({ page }) => {
    const key = (await newIssue(page.request)).split('-')[0]!
    await page.request.put(`/rest/api/3/project/${key}`, { data: { name: 'Datenschutzgrundverordnung'.repeat(3), description: 'x'.repeat(300) } })
    for (const path of [`/projects?q=${key}`, `/projects/${key}`]) {
      await open(page, path, locale, theme)
      await expect(page.locator('main bdi').first()).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
      await checkDialog(page, path.startsWith('/projects?') ? 'new project' : 'new member')
      if (path.startsWith('/projects?')) continue
      await page.keyboard.press('Escape')
      await expect(page.locator('dialog[open]')).toHaveCount(0)
      await page.locator('main article button').first().click()
      await expect(page.locator('#project-details textarea')).toBeVisible()
      await checkPage(page)
    }
  })
}
