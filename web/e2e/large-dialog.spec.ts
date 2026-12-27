import { expect, test, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { checkPage, open } from './helpers'

type Text = typeof en
const parts = (page: Page, text: Text = en) => {
  const large = page.getByRole('dialog', { name: text['components.largeDialog'] })
  const inner = page.getByRole('dialog', { name: text['people.add'] })
  return {
    opener: page.getByRole('button', { name: text['components.openLargeDialog'], exact: true }),
    large, inner,
    tab: (name: string) => large.getByRole('tab', { name }),
    // By role, because the closed inner dialog has a field with this label too.
    name: large.getByRole('textbox', { name: text['components.name'] + ' *' }),
    add: large.getByRole('button', { name: text['people.add'] }),
    person: inner.getByLabel(text['components.name'] + ' *'),
    // The page has a closed dialog with this title too.
    question: page.getByText(text['dialog.discardQuestion']).filter({ visible: true }),
  }
}
/** How far the content of the large dialog is scrolled. */
const scrolled = (page: Page) => page.locator('dialog[open] form#large-form').evaluate((form) => form.parentElement!.scrollTop)

test('the large dialog keeps its size, and its title and tabs stay in view', async ({ page, isMobile }) => {
  await open(page, '/components')
  const { opener, large, tab, name } = parts(page)
  await opener.click()
  await expect(name).toBeFocused()
  const box = await large.boundingBox()
  const window = page.viewportSize()!
  if (isMobile) expect(box).toEqual({ x: 0, y: 0, ...window })
  else expect(box!.width).toBeGreaterThan(768)
  await page.setViewportSize({ width: window.width, height: 520 })
  const small = await large.boundingBox()
  await tab('Notifications').click()
  expect(await large.boundingBox()).toEqual(small)
  await large.getByLabel('A project rule sends you a message').scrollIntoViewIfNeeded()
  expect(await scrolled(page)).toBeGreaterThan(0)
  await expect(large.getByRole('heading', { name: 'Large dialog' })).toBeInViewport({ ratio: 1 })
  await expect(large.getByRole('button', { name: 'Close' })).toBeInViewport({ ratio: 1 })
  await expect(tab('Notifications')).toBeInViewport({ ratio: 1 })
  // Another tab starts at its top.
  await tab('People').click()
  await expect.poll(() => scrolled(page)).toBe(0)
})

test('Escape twice closes the inner dialog, then the large one', async ({ page }) => {
  await open(page, '/components')
  const { opener, large, inner, tab, add, person } = parts(page)
  await page.setViewportSize({ width: page.viewportSize()!.width, height: 500 })
  await opener.click()
  await tab('People').click()
  await add.scrollIntoViewIfNeeded()
  const before = await scrolled(page)
  expect(before).toBeGreaterThan(0)
  await add.click()
  await expect(person).toBeFocused()

  await page.mouse.click(3, 3)
  await expect(inner).toBeVisible()
  await person.focus()
  await page.keyboard.press('Escape')
  await expect(inner).toBeHidden()
  await expect(large).toBeVisible()
  await expect(add).toBeFocused()
  await expect(tab('People')).toHaveAttribute('aria-selected', 'true')
  expect(await scrolled(page)).toBe(before)
  await page.keyboard.press('Escape')
  await expect(large).toBeHidden()
  await expect(opener).toBeFocused()
})

test('each dialog asks about its own changes, also those in another tab', async ({ page }) => {
  await open(page, '/components')
  const { opener, large, inner, tab, name, add, person, question } = parts(page)
  await opener.click()
  await name.fill('Shop')
  await tab('People').click()
  await add.click()
  await expect(person).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(inner).toBeHidden()
  await expect(question).toHaveCount(0)

  await add.click()
  await person.fill('Lea')
  await page.keyboard.press('Escape')
  await expect(inner.getByText('Discard your changes?')).toBeVisible()
  await expect(question).toHaveCount(1)
  await inner.getByRole('button', { name: 'Keep editing' }).click()
  await expect(person).toBeFocused()
  await person.press('Enter')
  await expect(inner).toBeHidden()
  await expect(large.getByRole('listitem').filter({ hasText: 'Lea' })).toBeVisible()
  await expect(add).toBeFocused()

  // Outside the large dialog, or on its own edge where it fills the window.
  await page.mouse.click(3, 3)
  await expect(large).toBeVisible()
  await expect(question).toHaveCount(0)
  await add.focus()
  await page.keyboard.press('Escape')
  await expect(question).toBeVisible()
  await large.getByRole('button', { name: 'Keep editing' }).click()
  await expect(add).toBeFocused()
  await tab('General').click()
  await expect(name).toHaveValue('Shop')
  await large.getByRole('button', { name: 'Close' }).click()
  await large.getByRole('button', { name: 'Discard' }).click()
  await expect(large).toBeHidden()
  await expect(opener).toBeFocused()
})

test('a failed save goes to the tab with the error', async ({ page }) => {
  await open(page, '/components')
  const { opener, large, tab, name } = parts(page)
  await opener.click()
  await tab('People').click()
  for (let i = 0; i < 2; i++) {
    await large.getByRole('button', { name: 'Save' }).click()
    await expect(name).toBeFocused()
    await expect(name).toHaveAccessibleDescription('Enter a name.')
    await tab('Notifications').click()
    await expect(tab('General')).toHaveAccessibleName('General Check this tab')
  }
  await tab('General').click()
  await name.fill('Shop')
  await name.press('Enter')
  await expect(large).toBeHidden()
})

for (const [locale, theme, text] of [['en', 'dark', en], ['de', 'light', de], ['he', 'light', he]] as const) {
  test(`the large dialog fits and is accessible in ${locale}, ${theme}`, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    await open(page, '/components', locale, theme)
    const { opener, large, inner, tab, add, person } = parts(page, text)
    const fits = async () => {
      expect(await page.evaluate(() => [document.documentElement, ...document.querySelectorAll('dialog[open], dialog[open] > div')]
        .map((e) => e.scrollWidth - e.clientWidth).filter((more) => more > 0))).toEqual([])
      await checkPage(page)
    }
    await opener.click()
    await expect(tab(text['components.general'])).toBeVisible()
    await fits()
    // The X is at the end of the title.
    const title = (await large.getByRole('heading').boundingBox())!
    const close = (await large.getByRole('button', { name: text['action.close'], exact: true }).boundingBox())!
    expect(close.x > title.x).toBe(locale !== 'he')

    await tab(text['components.general']).press(locale === 'he' ? 'ArrowLeft' : 'ArrowRight')
    await expect(tab(text['notification.title'])).toBeFocused()
    await expect(tab(text['notification.title'])).toHaveAttribute('aria-selected', 'true')
    await fits()
    await large.getByRole('button', { name: text['action.save'], exact: true }).click()
    await expect(tab(text['components.general'])).toContainText(text['screens.tabError'])
    await fits()
    await tab(text['people.title']).click()
    await add.click()
    await expect(person).toBeFocused()
    await fits()
    await page.keyboard.press('Escape')
    await expect(inner).toBeHidden()
    await expect(large).toBeVisible()
  })
}
