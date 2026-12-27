import AxeBuilder from '@axe-core/playwright'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import { doc, newIssue, open } from './helpers'

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const box = (page: Page) => page.getByRole('textbox', { name: 'Comment' })
const list = (page: Page) => page.getByRole('listbox', { name: 'People and groups to mention' })
const mention = (id: string, text: string) => ({ type: 'paragraph', content: [{ type: 'mention', attrs: { id, text } }] })
/** A name that nothing else has, and the part of it to type: three words are the most that the list follows. */
const unique = (kind: string) => {
  const part = crypto.randomUUID().slice(0, 8)
  return { name: `${kind} ${part}`, part }
}

async function newGroup(request: APIRequestContext, name: string) {
  const made = await request.post('/rest/api/3/group', { data: { name } })
  expect(made.status()).toBe(201)
  return (await made.json()).groupId as string
}

/** Gives groups the role Viewer in the project of an issue, so that its texts can mention them. */
async function giveRole(request: APIRequestContext, key: string, ...groupId: string[]) {
  expect((await request.post(`/rest/api/3/project/${key.split('-')[0]}/role/3`, { data: { groupId } })).status()).toBe(200)
}

// A mention tells at most 50 people: MostTold in internal/notifications.
const mostTold = 50
let crowd: Promise<{ id: string; name: string; part: string }> | undefined
/** A group with one member more than a mention tells. It is made once, because that takes a hundred requests. */
function largeGroup(request: APIRequestContext) {
  return (crowd ??= (async () => {
    const group = unique('Crowd')
    const id = await newGroup(request, group.name)
    for (let n = 0; n <= mostTold; n++) {
      const made = await request.post('/rest/api/3/user', { data: { displayName: `Crowd ${n}`, emailAddress: `${crypto.randomUUID()}@example.com`, products: [] } })
      expect(made.status()).toBe(201)
      const { accountId } = await made.json()
      expect((await request.post(`/rest/api/3/group/user?groupId=${id}`, { data: { accountId } })).status()).toBe(201)
    }
    return { id, ...group }
  })())
}

async function comment(page: Page, key: string) {
  await open(page, `/browse/${key}`)
  await button(page, 'Add comment').click()
}

test('a group is mentioned with the keyboard', async ({ page }) => {
  const key = await newIssue(page.request)
  const team = unique('Team')
  const id = await newGroup(page.request, team.name)
  await giveRole(page.request, key, id)
  await comment(page, key)

  // Groups come after people, and say in words that they are groups.
  await box(page).pressSequentially('Ask @')
  await expect(list(page).getByRole('option').last()).toHaveText(new RegExp(`^${team.name}\\s*Group$`))
  await expect(list(page).getByRole('option').first()).toHaveAttribute('aria-selected', 'true')
  await expect(list(page).getByRole('option').first()).not.toContainText(team.name)
  // The arrow keys go round, from the first person to the last group.
  await page.keyboard.press('ArrowUp')
  await expect(list(page).getByRole('option').last()).toHaveAttribute('aria-selected', 'true')

  await box(page).pressSequentially(team.part)
  const option = list(page).getByRole('option', { name: team.name })
  await expect(list(page).getByRole('option')).toHaveCount(1)
  await expect(option).toHaveAttribute('aria-selected', 'true')
  await expect(box(page)).toHaveAttribute('aria-activedescendant', (await option.getAttribute('id'))!)
  await expect(page.getByRole('status').filter({ hasText: 'Matches: 1' })).toBeAttached()
  await page.keyboard.press('Enter')
  await expect(list(page)).toHaveCount(0)
  await box(page).pressSequentially('first')
  await button(page, 'Add comment').click()
  const saved = page.locator('[data-comment]')
  await expect(saved).toContainText(`Ask @${team.name} first`)
  await expect(saved.locator('[data-mention]')).toHaveText('@' + team.name)

  const { comments } = await (await page.request.get(`/rest/api/3/issue/${key}/comment`)).json()
  expect(comments[0].body.content[0].content[1]).toEqual({ type: 'mention', attrs: { id, text: '@' + team.name } })
})

test('a group that is too large is listed, says why, and can’t be chosen', async ({ page }) => {
  const key = await newIssue(page.request)
  const large = await largeGroup(page.request)
  await giveRole(page.request, key, large.id)
  await comment(page, key)

  await box(page).pressSequentially('@' + large.part)
  const option = list(page).getByRole('option', { name: large.name })
  await expect(list(page).getByRole('option')).toHaveCount(1)
  await expect(option).toHaveAttribute('aria-disabled', 'true')
  await expect(option).toContainText('Group, too large: a mention would tell too many people')
  await expect(box(page)).toHaveAttribute('aria-activedescendant', (await option.getAttribute('id'))!)

  // Enter, Tab and a click leave the text as it is, and the list open. Playwright
  // itself waits for an option that can be chosen, so the click is forced.
  await page.keyboard.press('Enter')
  await page.keyboard.press('Tab')
  await option.click({ force: true })
  await expect(box(page)).toBeFocused()
  await expect(box(page)).toHaveText('@' + large.part)
  await expect(box(page).locator('p')).toHaveCount(1)
  await expect(box(page).locator('[data-mention]')).toHaveCount(0)
  await expect(option).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(list(page)).toBeHidden()
  await expect(box(page)).toBeFocused()
})

test('a mention of a group shows its current name, or the saved one', async ({ page }) => {
  const key = await newIssue(page.request)
  const [before, now] = [unique('Old').name, unique('New').name]
  const id = await newGroup(page.request, before)
  const description = doc(mention(id, '@' + before), mention(crypto.randomUUID(), '@Deleted group'))
  expect((await page.request.put(`/rest/api/3/issue/${key}`, { data: { fields: { description } } })).status()).toBe(204)
  expect((await page.request.put(`/rest/gidora/1/group/${id}`, { data: { name: now } })).status()).toBe(204)

  await open(page, `/browse/${key}`)
  await expect(page.locator('[data-mention]')).toHaveText(['@' + now, '@Deleted group'])
  await button(page, 'Edit: Description').click()
  await expect(page.getByRole('textbox', { name: 'Description' }).locator('[data-mention]')).toHaveText(['@' + now, '@Deleted group'])
})

const addComment = { en: 'Add comment', de: 'Kommentar hinzufügen', he: 'הוספת תגובה' }
for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the list with groups fits a phone and passes accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    const key = await newIssue(page.request)
    // Both groups have the same part in their names, and nobody else has.
    const large = await largeGroup(page.request)
    const team = `Team ${locale} ${large.part}`
    await giveRole(page.request, key, large.id, await newGroup(page.request, team))
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, `/browse/${key}`, locale, theme)
    await page.getByRole('button', { name: addComment[locale], exact: true }).click()
    await page.locator('[contenteditable=true]').pressSequentially('@' + large.part)
    const options = page.getByRole('listbox').getByRole('option')
    await expect(options).toHaveCount(2)
    await expect(options.filter({ hasText: team })).toHaveAttribute('aria-selected', 'true')
    await expect(options.filter({ hasText: large.name })).toHaveAttribute('aria-disabled', 'true')
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
