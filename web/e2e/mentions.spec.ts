import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { doc, newIssue, open } from './helpers'

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const box = (page: Page) => page.getByRole('textbox', { name: 'Comment' })
const list = (page: Page) => page.getByRole('listbox', { name: 'People and groups to mention' })
const mention = (id: string, text: string) => ({ type: 'paragraph', content: [{ type: 'mention', attrs: { id, text } }] })

async function comment(page: Page) {
  const key = await newIssue(page.request)
  await open(page, `/browse/${key}`)
  await button(page, 'Add comment').click()
  return key
}

test('someone is mentioned with the keyboard', async ({ page }) => {
  const key = await comment(page)
  await box(page).pressSequentially('Ask ada@example.com or @')
  await expect(list(page).getByRole('option').first()).toBeVisible()
  await box(page).pressSequentially('ada')
  const option = list(page).getByRole('option', { name: 'Ada Bello' })
  await expect(option).toHaveAttribute('aria-selected', 'true')
  await expect(list(page).getByRole('option')).toHaveCount(1)
  await expect(box(page)).toHaveAttribute('aria-activedescendant', (await option.getAttribute('id'))!)
  await expect(page.getByRole('status').filter({ hasText: 'Matches: 1' })).toBeAttached()
  await page.keyboard.press('Enter')
  await expect(list(page)).toHaveCount(0)
  await box(page).pressSequentially('first')
  await button(page, 'Add comment').click()
  const saved = page.locator('[data-comment]')
  await expect(saved).toContainText('Ask ada@example.com or @Ada Bello first')
  await expect(saved.locator('[data-mention]')).toHaveText('@Ada Bello')

  const { comments } = await (await page.request.get(`/rest/api/3/issue/${key}/comment`)).json()
  const { accountId } = await (await page.request.get('/rest/api/3/myself')).json()
  expect(comments[0].body.content[0].content[1]).toEqual({ type: 'mention', attrs: { id: accountId, text: '@Ada Bello' } })
})

test('the list closes with Escape and says when nobody matches', async ({ page }) => {
  await comment(page)
  await button(page, 'Mention someone').click()
  await expect(box(page)).toBeFocused()
  await expect(list(page).getByRole('option').first()).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(list(page)).toBeHidden()
  await expect(box(page)).toBeFocused()
  await box(page).pressSequentially('ada')
  await expect(list(page)).toBeHidden()
  await box(page).pressSequentially(' and @zzz')
  await expect(page.getByText('No one who can see this matches.').first()).toBeVisible()
})

test('a mention shows the current name, or the saved one', async ({ page }) => {
  const key = await newIssue(page.request)
  const { accountId } = await (await page.request.get('/rest/api/3/myself')).json()
  const description = doc(mention(accountId, '@Old name'), mention('someone-else', '@Hidden person'))
  expect((await page.request.put(`/rest/api/3/issue/${key}`, { data: { fields: { description } } })).status()).toBe(204)
  await open(page, `/browse/${key}`)
  await expect(page.locator('[data-mention]')).toHaveText(['@Ada Bello', '@Hidden person'])
  await button(page, 'Edit: Description').click()
  await expect(page.getByRole('textbox', { name: 'Description' }).locator('[data-mention]')).toHaveText(['@Ada Bello', '@Hidden person'])
})

for (const [locale, theme] of [['en', 'dark'], ['he', 'light']] as const) {
  test(`the list fits and passes accessibility checks in ${locale}, ${theme}`, async ({ page }) => {
    const key = await newIssue(page.request)
    await open(page, `/browse/${key}`, locale, theme)
    await page.getByRole('button', { name: locale === 'en' ? 'Add comment' : 'הוספת תגובה', exact: true }).click()
    await page.locator('[contenteditable=true]').pressSequentially('@')
    await expect(page.getByRole('listbox').getByRole('option').first()).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  })
}
