import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { open } from './helpers'

test('the language menu works by keyboard, and the choice survives a reload', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('button', { name: 'Language' }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('menuitemradio', { name: 'English' })).toBeFocused()
  const names = await page.getByRole('menuitemradio').allTextContents()
  await page.keyboard.press('Home')
  for (const name of names) {
    if (name.trim() === 'Deutsch') break
    await page.keyboard.press('ArrowDown')
  }
  await page.keyboard.press('Enter')

  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Startseite')
  await expect(page.getByRole('button', { name: 'Sprache' })).toBeFocused()
  await page.reload()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Startseite')
})

test('the theme changes the colors', async ({ page }) => {
  await open(page, '/')
  const background = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor)
  expect(await background()).toBe('rgb(255, 255, 255)')
  await page.getByRole('button', { name: 'Theme' }).click()
  await page.getByRole('menuitemradio', { name: 'Dark' }).click()
  expect(await background()).toBe('rgb(18, 18, 18)')
})

test('navigation marks the page, names the tab and moves focus to the heading', async ({ page, isMobile }) => {
  await open(page, '/')
  if (isMobile) await page.getByRole('button', { name: 'Open the main menu' }).click()
  await page.getByRole('link', { name: 'Backlog' }).click()

  await expect(page).toHaveTitle('Backlog · Gidora')
  await expect(page.getByRole('heading', { level: 1, name: 'Backlog' })).toBeFocused()
  await expect(page.getByRole('dialog')).toBeHidden()
  if (isMobile) await page.getByRole('button', { name: 'Open the main menu' }).click()
  await expect(page.getByRole('link', { name: 'Backlog' })).toHaveAttribute('aria-current', 'page')
})

test('an unknown address says so', async ({ page }) => {
  await open(page, '/no/such/page')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Page not found')
})

test('a dialog closes only on purpose', async ({ page }) => {
  await open(page, '/components')
  const opener = page.getByRole('button', { name: 'Open the dialog' })
  const dialog = page.getByRole('dialog', { name: 'Dialog' })
  await opener.click()
  await expect(dialog.getByLabel('Name')).toBeFocused()

  await page.mouse.click(5, 5)
  await expect(dialog).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(opener).toBeFocused()

  await opener.click()
  await dialog.getByLabel('Name').fill('Something')
  await dialog.getByRole('button', { name: 'Close' }).click()
  await expect(dialog.getByText('Discard your changes?')).toBeVisible()
  await dialog.getByRole('button', { name: 'Keep editing' }).click()
  await expect(dialog.getByLabel('Name')).toHaveValue('Something')
  await dialog.getByRole('button', { name: 'Close' }).click()
  await dialog.getByRole('button', { name: 'Discard' }).click()
  await expect(dialog).toBeHidden()
})

for (const path of ['/', '/components', '/account']) {
  for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
    test(`${path} in ${locale}, ${theme}: fits the window and passes accessibility checks`, async ({ page }) => {
      await open(page, path, locale, theme)
      await expect(page.locator('html')).toHaveAttribute('dir', locale === 'he' ? 'rtl' : 'ltr')
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    })
  }
}
