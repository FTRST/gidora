import type { Page } from '@playwright/test'

/** Opens a page with a language and theme already chosen. */
export async function open(page: Page, path: string, locale = 'en', theme = 'light') {
  await page.addInitScript(([l, t]) => {
    localStorage.setItem('gidora.locale', l!)
    localStorage.setItem('gidora.theme', t!)
  }, [locale, theme])
  await page.goto(path)
  await page.locator('h1').waitFor()
  await page.evaluate(() => document.fonts.ready)
}
