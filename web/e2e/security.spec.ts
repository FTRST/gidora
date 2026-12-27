import { expect, test } from '@playwright/test'
import { checkPage, choose, newIssue, open } from './helpers'

test('set a default level and create a private issue', async ({ page }) => {
  const project = (await newIssue(page.request)).split('-')[0]!
  const name = crypto.randomUUID()
  await open(page, '/people/security')
  const main = page.getByRole('main')
  await main.getByRole('button', { name: 'Add scheme' }).click()
  const adding = page.getByRole('dialog', { name: 'Add scheme' })
  await adding.getByLabel('Scheme name').fill(name)
  await adding.getByRole('button', { name: 'Add scheme' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(name)
  const edit = main.getByRole('button', { name: 'Edit scheme' })
  await edit.click()
  const editing = page.getByRole('dialog', { name: 'Edit scheme' })
  await editing.getByRole('tab', { name: 'Levels' }).click()
  await editing.getByRole('button', { name: 'Add level' }).click()
  // A refused save opens the tab with the mistake again.
  await editing.getByRole('tab', { name: 'Details' }).click()
  await editing.getByRole('button', { name: 'Save' }).click()
  await expect(editing.getByLabel('Level name')).toBeFocused()
  await editing.getByLabel('Level name').fill('Private')
  await editing.getByLabel('Default level').check()
  await editing.getByRole('button', { name: 'Add member' }).click()
  const member = page.getByRole('dialog', { name: 'Add member' })
  await member.getByLabel('Who can see issues at this level').selectOption({ label: 'The reporter' })
  await member.getByRole('button', { name: 'Add member' }).click()
  await expect(member).toBeHidden()
  await editing.getByRole('button', { name: 'Save' }).click()
  await expect(editing).toBeHidden()
  await expect(edit).toBeFocused()
  await expect(main.getByRole('listitem').filter({ has: page.getByRole('heading', { name: 'Private' }) })).toContainText(/Default level.*The reporter/)
  await page.goto(`/projects/${project}`)
  await main.getByRole('button', { name: 'Change issue security scheme' }).click()
  const change = page.getByRole('dialog', { name: 'Change issue security scheme' })
  await choose(change.getByLabel('Issue security scheme'), name)
  await change.getByRole('button', { name: 'Save' }).click()
  await expect(change).toBeHidden()
  await expect(main.getByRole('link', { name })).toBeVisible()
  await page.goto(`/browse/${project}-1`)
  await expect(main.getByRole('heading', { level: 1 })).toHaveText('It breaks')
  await page.getByRole('button', { name: 'Create issue' }).first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Summary').fill('Restricted')
  await choose(dialog.getByLabel('Security level'), 'Private')
  await dialog.getByRole('button', { name: 'Create', exact: true }).click()
  await expect(main.getByRole('button', { name: 'Edit: Security level' })).toContainText('Private')
})

test('leaves an issue when reassignment ends access', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, '/browse/' + key)
  const main = page.getByRole('main')
  await main.getByRole('button', { name: 'Edit: Assignee' }).click()
  await choose(main.getByLabel('Assignee', { exact: true }), 'Ada Bello')
  let saved = false
  await page.route('**/rest/api/3/issue/' + key, async route => {
    if (route.request().method() === 'PUT') {
      const response = await route.fetch()
      saved = response.status() === 204
      await route.fulfill({ response })
    } else if (saved) await route.fulfill({ status: 404, json: {} })
    else await route.continue()
  })
  await main.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(main.getByText('Changes saved. You can no longer see this issue.')).toBeVisible()
  await expect(page).toHaveURL(/projects\//)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`issue security fits and is accessible in ${locale}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const reply = await page.request.post('/rest/api/3/issuesecurityschemes', {
      data: { name: crypto.randomUUID(), levels: [{ name: 'Private', members: [{ type: 'reporter' }] }] },
    })
    await open(page, `/people/security/${(await reply.json()).id}`, locale, theme)
    await expect(page.locator('main li').first()).toBeVisible()
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await fits()
    await page.locator('main button').first().click()
    await page.getByRole('dialog').getByRole('tab').last().click()
    await expect(page.locator('#levels input').first()).toBeVisible()
    await fits()
  })
}
