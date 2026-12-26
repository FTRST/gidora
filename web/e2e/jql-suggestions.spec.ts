import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { newIssue, open } from './helpers'

const box = (page: Page) => page.locator('main').getByRole('combobox')
const options = (page: Page) => page.getByRole('option')
const option = (page: Page, name: string) => page.getByRole('option', { name, exact: true })

/** Opens the search with the JQL field, which a query with OR shows by itself. */
async function start(page: Page, locale = 'en', theme = 'light') {
  await open(page, '/search?jql=' + encodeURIComponent('type = Bug OR type = Task'), locale, theme)
  await expect(box(page)).toBeVisible()
  await box(page).fill('')
}

test('a query is put together with the keyboard only', async ({ page }) => {
  const key = await newIssue(page.request)
  const project = key.split('-')[0]!
  await start(page)
  await box(page).pressSequentially('proj')
  await expect(option(page, 'project')).toBeVisible()
  await expect(page.getByRole('status').filter({ hasText: /^Suggestions: \d+/ })).toBeAttached()
  await expect(box(page)).not.toHaveAttribute('aria-activedescendant')
  await box(page).press('ArrowDown')
  await expect(option(page, 'project')).toHaveAttribute('aria-selected', 'true')
  await expect(box(page)).toHaveAttribute('aria-activedescendant', (await option(page, 'project').getAttribute('id'))!)
  await box(page).press('Enter')
  await expect(box(page)).toHaveValue('project ')
  await expect(option(page, '=')).toBeVisible()
  await box(page).press('ArrowDown')
  await box(page).press('Tab')
  await expect(box(page)).toHaveValue('project = ')
  // Without the last letter, since the list closes when its only match is already there.
  await box(page).pressSequentially(project.toLowerCase().slice(0, -1))
  await expect(option(page, `Demo shop (${project})`)).toBeVisible()
  await box(page).press('ArrowUp')
  await box(page).press('Enter')
  await expect(box(page)).toHaveValue(`project = ${project} `)
  await expect(option(page, 'AND')).toBeVisible()
  // Nothing is chosen, so this searches.
  await box(page).press('Enter')
  await expect(options(page)).toHaveCount(0)
  await expect(page.getByRole('link', { name: new RegExp(key) }).filter({ visible: true }).first()).toBeVisible()
  await expect(page.getByText('Showing 1 of 1')).toBeVisible()
  await expect(box(page)).toBeFocused()
})

test('Escape closes only the list, and an arrow key opens it again', async ({ page }) => {
  await start(page)
  await box(page).pressSequentially('status = ')
  await expect(option(page, 'In Progress')).toBeVisible()
  await box(page).press('Escape')
  await expect(options(page)).toHaveCount(0)
  await expect(box(page)).toHaveValue('status = ')
  await expect(box(page)).toBeFocused()
  await box(page).press('ArrowDown')
  await option(page, 'In Progress').click()
  await expect(box(page)).toHaveValue('status = "In Progress" ')
  await expect(box(page)).toBeFocused()
  await expect(option(page, 'ORDER BY')).toBeVisible()
  // Without a choice, Tab leaves the field.
  await box(page).press('Tab')
  await expect(options(page)).toHaveCount(0)
  await expect(box(page)).not.toBeFocused()
})

test('a list is filled by pointer, and a word inside the query is replaced', async ({ page }) => {
  const key = await newIssue(page.request, { labels: ['a"b'] })
  await start(page)
  await box(page).pressSequentially('labels ')
  await option(page, 'IN').click()
  await expect(box(page)).toHaveValue('labels IN (')
  await box(page).fill('labels IN ("a\\"')
  await option(page, 'a"b').click()
  await expect(box(page)).toHaveValue('labels IN ("a\\"b"')
  await box(page).pressSequentially(`) AND key = ${key}`)
  await box(page).press('Enter')
  await expect(page.getByText('Showing 1 of 1')).toBeVisible()

  await box(page).fill('statu = Done')
  for (let i = 0; i < 'u = Done'.length; i++) await box(page).press('ArrowLeft')
  await box(page).press('ArrowDown')
  await option(page, 'statusCategory').click()
  await expect(box(page)).toHaveValue('statusCategory = Done')
})

test('searching works without suggestions', async ({ page }) => {
  let asked = 0
  await page.route('**/rest/api/3/jql/autocompletedata**', (route) => {
    asked++
    return route.fulfill({ status: 500, json: {} })
  })
  await start(page)
  await box(page).fill('type = Bug')
  await expect.poll(() => asked).toBeGreaterThan(0)
  await box(page).press('Enter')
  await expect(page).toHaveURL(/jql=type(\+|%20)=(\+|%20)Bug$/)
  await expect(page.getByText(/Showing \d+ of/)).toBeVisible()
  await expect(options(page)).toHaveCount(0)
  await expect(page.locator('main').getByRole('alert').filter({ hasText: /\S/ })).toHaveCount(0)
})

test('an old answer never appears in another place', async ({ page }) => {
  let release = () => {}
  const held = new Promise<void>((resolve) => { release = resolve })
  await page.route('**/autocompletedata/suggestions?*fieldName=status&*', async (route) => {
    await held
    await route.fulfill({ json: { results: [{ value: 'Late', displayName: 'Late' }] } }).catch(() => {})
  })
  await start(page)
  const request = page.waitForRequest('**/autocompletedata/suggestions?*')
  await box(page).fill('status = ')
  await request
  await box(page).fill('priority = ')
  await expect(option(page, 'Highest')).toBeVisible()
  release()
  await box(page).fill('priority = Low')
  await expect(option(page, 'Lowest')).toBeVisible()
  await expect(option(page, 'Late')).toHaveCount(0)
})

test('keys of an input method are left alone', async ({ page }) => {
  await start(page)
  await box(page).focus()
  const client = await page.context().newCDPSession(page)
  await client.send('Input.imeSetComposition', { text: 'stat', selectionStart: 4, selectionEnd: 4 })
  await expect(box(page)).toHaveValue('stat')
  await expect(options(page)).toHaveCount(0)
  await client.send('Input.insertText', { text: 'stat' })
  await expect(option(page, 'status')).toBeVisible()
})

for (const [locale, theme, detail] of [['en', 'dark', ''], ['de', 'light', 'In Arbeit'], ['he', 'light', 'בתהליך']] as const) {
  test(`suggestions in ${locale}, ${theme} fit and pass accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const label = 'x'.repeat(200) + Math.random().toString(36).slice(2)
    await newIssue(page.request, { labels: [label] })
    await start(page, locale, theme)
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    await box(page).fill('labels = ' + label.slice(-12))
    await expect(option(page, label)).toBeVisible()
    await check()
    await box(page).fill('status = ')
    const progress = options(page).filter({ hasText: 'In Progress' })
    await expect(progress).toHaveText('In Progress' + detail)
    await box(page).press('ArrowDown')
    await check()
    // JQL stays left to right.
    await expect(box(page)).toHaveCSS('direction', 'ltr')
    await progress.click()
    await expect(box(page)).toHaveValue('status = "In Progress" ')
  })
}
