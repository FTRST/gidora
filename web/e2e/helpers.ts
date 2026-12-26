import { expect, type APIRequestContext, type Page } from '@playwright/test'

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

export const paragraph = (text: string) => ({ type: 'paragraph', content: [{ type: 'text', text }] })
export const doc = (...content: object[]) => ({ type: 'doc', version: 1, content })

/** Adds an issue in a project of its own and returns its key. */
export async function newIssue(request: APIRequestContext, fields: object = {}) {
  const key = `T${Math.random().toString(36).slice(2, 10).toUpperCase()}`
  expect((await request.post('/rest/api/3/project', { data: { key, name: 'Demo shop' } })).status()).toBe(201)
  const reply = await request.post('/rest/api/3/issue', { data: { fields: { project: { key }, issuetype: { name: 'Bug' }, summary: 'It breaks', ...fields } } })
  expect(reply.status(), await reply.text()).toBe(201)
  return `${key}-1`
}
