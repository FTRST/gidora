import { expect, test, type Page } from '@playwright/test'
import { checkPage, doc, newIssue, open, paragraph } from './helpers'

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const tab = (page: Page, name: string) => page.getByRole('tab', { name, exact: true })
const box = (page: Page) => page.getByRole('textbox', { name: 'Comment' })
const comments = (page: Page) => page.locator('[data-comment]')
const addComment = async (page: Page, key: string, text: string) =>
  expect((await page.request.post(`/rest/api/3/issue/${key}/comment`, { data: { body: doc(paragraph(text)) } })).status()).toBe(201)

test('comments are written, edited and deleted', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}`)
  await expect(page.getByText('No comments yet')).toBeVisible()
  await button(page, 'Add comment').click()
  await expect(box(page)).toBeFocused()
  await button(page, 'Add comment').click()
  await expect(box(page)).toHaveAccessibleDescription('Write a comment first.')
  await expect(box(page)).toBeFocused()
  await box(page).pressSequentially('I saw **this** too')
  await button(page, 'Add comment').click()
  await expect(comments(page).locator('strong')).toHaveText('this')
  await expect(comments(page)).toContainText('Ada Bello')
  await expect(comments(page)).not.toContainText('Edited')
  await expect(box(page)).toHaveCount(0)
  await expect(button(page, 'Add comment')).toBeFocused()

  await button(page, 'Edit comment').click()
  await expect(box(page)).toBeFocused()
  await page.keyboard.press('ControlOrMeta+End')
  await box(page).pressSequentially(', twice')
  await button(page, 'Save').click()
  await expect(comments(page)).toContainText('I saw this too, twice')
  await expect(comments(page)).toContainText('Edited')
  await expect(button(page, 'Edit comment')).toBeFocused()
  await page.reload()
  await expect(comments(page)).toContainText('I saw this too, twice')

  await button(page, 'Delete comment').click()
  const question = page.getByRole('dialog', { name: 'Delete this comment?' })
  await question.getByRole('button', { name: 'Cancel' }).click()
  await expect(comments(page)).toHaveCount(1)
  await button(page, 'Delete comment').click()
  await question.getByRole('button', { name: 'Delete' }).click()
  await expect(comments(page)).toHaveCount(0)
  await expect(page.getByText('No comments yet')).toBeVisible()
  await expect(button(page, 'Add comment')).toBeFocused()
})

test('a comment that isn’t saved stays, and asks before it’s lost', async ({ page }) => {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}`)
  await button(page, 'Add comment').click()
  await box(page).pressSequentially('Half done')
  await page.route('**/comment', (route) => (route.request().method() === 'POST' ? route.abort() : route.continue()))
  await button(page, 'Add comment').click()
  await expect(box(page)).toHaveAccessibleDescription(/could not be saved/)

  // Looking at the history doesn't lose it.
  await tab(page, 'History').click()
  await expect(box(page)).toBeHidden()
  await tab(page, 'Comments').click()
  await expect(box(page)).toHaveText('Half done')

  const question = page.getByRole('dialog', { name: 'Discard your changes?' })
  await page.getByRole('link', { name: 'GIDORA' }).click()
  await question.getByRole('button', { name: 'Keep editing' }).click()
  await button(page, 'Cancel').click()
  await question.getByRole('button', { name: 'Keep editing' }).click()
  await expect(box(page)).toHaveText('Half done')
  await button(page, 'Cancel').click()
  await question.getByRole('button', { name: 'Discard' }).click()
  await expect(box(page)).toHaveCount(0)
})

test('long lists come in pages, and a new comment shows after the others', async ({ page }) => {
  const key = await newIssue(page.request)
  for (let n = 1; n <= 52; n++) await addComment(page, key, `Comment number ${n}`)
  await open(page, `/browse/${key}`)
  await expect(comments(page)).toHaveCount(50)
  await expect(comments(page).first()).toContainText('Comment number 1')
  await button(page, 'Show more').click()
  await expect(comments(page)).toHaveCount(52)
  await expect(button(page, 'Show more')).toHaveCount(0)

  await page.reload()
  await expect(comments(page)).toHaveCount(50)
  await button(page, 'Add comment').click()
  await box(page).pressSequentially('The last one')
  await button(page, 'Add comment').click()
  await expect(comments(page)).toHaveCount(53)
  await expect(comments(page).last()).toContainText('The last one')
})

test('the history shows who changed what, and is in the address', async ({ page }) => {
  const key = await newIssue(page.request, { priority: { name: 'Low' }, labels: ['old'] })
  await open(page, `/browse/${key}`)
  await tab(page, 'History').click()
  await expect(page).toHaveURL(`/browse/${key}?activity=history`)
  await expect(tab(page, 'History')).toHaveAttribute('aria-selected', 'true')
  const entries = page.locator('ol > li')
  await expect(entries).toHaveText([/Ada Bello[^]*Created the issue/])

  // A change on the page shows up without loading the page again.
  await page.getByRole('button', { name: 'Edit: Due date' }).click()
  await page.getByLabel('Due date').fill('2027-01-31')
  await button(page, 'Save').click()
  await expect(entries).toHaveCount(2)
  await expect(entries.last()).toContainText('Ada Bello')
  await expect(entries.last().locator('dl')).toHaveText(/Due date\s*Before:\s*None\s*After:\s*Jan 31, 2027/)

  const fields = { summary: 'It works', priority: { name: 'High' }, labels: [], description: doc(paragraph('New text')) }
  expect((await page.request.put(`/rest/api/3/issue/${key}`, { data: { fields } })).status()).toBe(204)
  await page.reload()
  await expect(entries).toHaveCount(3)
  const last = entries.last().locator('dl > div')
  await expect(last).toHaveText([/Summary\s*Before:\s*It breaks\s*After:\s*It works/, /Description\s*Changed/, /Priority\s*Before:\s*Low\s*After:\s*High/, /Labels\s*Before:\s*old\s*After:\s*None/])
  await tab(page, 'Comments').click()
  await expect(page).toHaveURL(`/browse/${key}`)
})

test('a failure to load comments leaves the rest of the page alone', async ({ page }) => {
  const key = await newIssue(page.request)
  await addComment(page, key, 'Here I am')
  await page.route('**/comment?*', (route) => route.abort())
  await open(page, `/browse/${key}`)
  await expect(page.getByText('Something went wrong')).toBeVisible()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('It breaks')
  await expect(page.getByRole('button', { name: 'Edit: Summary' })).toBeVisible()
  await page.unroute('**/comment?*')
  await button(page, 'Try again').click()
  await expect(comments(page)).toContainText('Here I am')
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`comments and history in ${locale}, ${theme}: fit the window and pass accessibility checks`, async ({ page }) => {
    const long = 'Datenschutzgrundverordnungskonforme'.repeat(4)
    const key = await newIssue(page.request)
    await addComment(page, key, long)
    const reply = await page.request.put(`/rest/api/3/issue/${key}`, { data: { fields: { summary: long, labels: [long, 'עברית'], priority: { name: 'High' }, assignee: null, duedate: '2027-01-31' } } })
    expect(reply.status()).toBe(204)
    await open(page, `/browse/${key}`, locale, theme)
    await expect(comments(page)).toHaveCount(1)
    const fits = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      await checkPage(page)
    }
    await fits()
    const buttons = page.locator('.issue-activity').getByRole('button')
    await expect(buttons).toHaveCount(4) // log work, edit, delete and add
    for (const one of [...await buttons.all(), ...await page.locator('.issue-activity').getByRole('tab').all()]) expect((await one.boundingBox())!.height).toBeGreaterThanOrEqual(44)
    await page.locator('[data-add]').click()
    await expect(page.locator('.issue-activity [contenteditable=true]')).toBeFocused()
    await fits()
    await page.goto(`/browse/${key}?activity=history`)
    await expect(page.locator('ol > li')).toHaveCount(2)
    await fits()
  })
}
