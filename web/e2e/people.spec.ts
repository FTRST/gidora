import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'
import { password } from './setup'

test('invite a viewer, set a password, change the role and revoke access', async ({ page, browser, baseURL }) => {
  const issue = await newIssue(page.request)
  const project = '/projects/' + issue.split('-')[0]
  const email = `mei-${crypto.randomUUID()}@example.com`
  await open(page, '/account')
  await page.getByRole('link', { name: 'People' }).click()
  await page.getByRole('button', { name: 'Add person' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name').fill('Mei Tanaka')
  await dialog.getByLabel('Email address').fill(email)
  await dialog.getByRole('button', { name: 'Add person' }).click()
  const link = await dialog.getByRole('textbox', { name: 'Password link' }).inputValue()
  await expect(dialog.getByRole('textbox')).toHaveCount(1) // the form is gone
  expect(new URL(link).pathname).toBe('/password')
  expect(new URL(link).hash.length).toBeGreaterThan(1)
  await page.keyboard.press('Escape')
  const [person] = await (await page.request.get('/rest/gidora/1/people?query=' + email)).json()
  await page.goto(project)
  await page.getByRole('button', { name: 'Add member' }).click()
  await dialog.getByLabel('Person').selectOption(person.user.accountId)
  await dialog.getByLabel('Project role').selectOption('Viewer')
  await dialog.getByRole('button', { name: 'Add member' }).click()
  await expect(page.getByText(/Mei Tanaka · Viewer/)).toBeVisible()

  const viewer = await browser.newPage({ baseURL, storageState: { cookies: [], origins: [] } })
  await open(viewer, link)
  await viewer.getByLabel('New password').fill(password)
  await viewer.getByRole('button', { name: 'Save' }).click()
  await viewer.getByLabel('Email address').fill(email)
  await viewer.getByLabel('Password').fill(password)
  await viewer.getByRole('button', { name: 'Sign in' }).click()
  await expect(viewer).toHaveURL('/')
  await viewer.goto('/people')
  await expect(viewer).toHaveURL('/')
  await viewer.goto('/browse/' + issue)
  await expect(viewer.getByRole('heading', { name: 'It breaks' })).toBeVisible()
  await viewer.getByRole('button', { name: 'Create issue' }).click()
  await expect(viewer.getByText(/You need a project before/)).toBeVisible()
  await viewer.keyboard.press('Escape')
  await expect(viewer.getByRole('button', { name: /^Edit/ })).toHaveCount(0)
  await page.getByRole('button', { name: 'Change role' }).click()
  await dialog.getByLabel('Project role').selectOption('Member')
  await dialog.getByRole('button', { name: 'Change role' }).click()
  await expect(page.getByText(/Mei Tanaka · Member/)).toBeVisible()
  await viewer.reload()
  await expect(viewer.getByRole('button', { name: 'Edit all' })).toBeVisible()
  await page.goto('/people')
  await page.getByLabel('Find by name or email').fill(email)
  const row = page.getByRole('listitem').filter({ hasText: email })
  await row.getByRole('button', { name: 'Deactivate' }).click()
  await dialog.getByRole('button', { name: 'Deactivate' }).click()
  await expect(row.getByRole('button', { name: 'Reactivate' })).toBeVisible()
  await viewer.reload()
  await expect(viewer.getByRole('heading', { name: 'Sign in' })).toBeVisible()
  await viewer.close()
  await row.getByRole('button', { name: 'Reactivate' }).click()
  await dialog.getByRole('button', { name: 'Reactivate' }).click()
  await expect(row.getByRole('button', { name: 'Deactivate' })).toBeVisible()
  await page.goto(project)
  await page.getByRole('button', { name: 'Remove from project' }).click()
  await dialog.getByRole('button', { name: 'Remove from project' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('button', { name: 'Add member' })).toBeVisible()
  await expect(page.getByRole('listitem').filter({ hasText: 'Mei Tanaka' })).toHaveCount(0)
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`people and password pages fit and are accessible in ${locale}, ${theme}`, async ({ page }) => {
    for (const path of ['/people', '/password']) {
      await open(page, path, locale, theme)
      if (path === '/people') await expect(page.locator('main li').first()).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}
