import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { createMockServer } from '../mock/server'
import { answerWith, open } from './helpers'

test.beforeEach(({ page }) => answerWith(page, createMockServer()))
const consent = '/oauth/authorize?response_type=code&client_id=reports&redirect_uri=https%3A%2F%2Freports.example.org%2Fback&scope=read%3Ajira-work&code_challenge_method=S256&code_challenge=' + 'a'.repeat(43)

for (const [locale, theme] of [['en','dark'],['de','light'],['he','light']] as const) {
  test('OAuth fits and is accessible in ' + locale, async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 700 })
    for (const path of ['/people/programs', consent, '/account']) {
      await open(page, path, locale, theme)
      await expect(page.getByRole('main').getByText('Reports', { exact: true }).first()).toBeVisible()
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
  })
}

test('registers a program and shows its secret only once', async ({ page }) => {
  await open(page, '/people/programs')
  await page.getByRole('button', { name: 'Add program' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Name *').fill('Release notes')
  await dialog.getByLabel('Return addresses *').fill('https://notes.example.org/back')
  await dialog.getByRole('checkbox', { name: /Read projects/ }).check()
  await dialog.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(dialog.getByRole('textbox', { name: 'Client secret' })).toHaveValue(/.+/)
  await dialog.getByRole('button', { name: 'Close', exact: true }).last().click()
  await page.reload()
  await expect(page.getByText('Release notes', { exact: true })).toBeVisible()
  await expect(page.getByText('Client secret', { exact: true })).not.toBeVisible()
})

test('withdraws access and asks again', async ({ page }) => {
  await open(page, '/account')
  await page.getByRole('button', { name: 'Revoke access', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Revoke access' }).click()
  await expect(page.getByText('You haven’t allowed any programs yet.')).toBeVisible()
  await page.route('https://reports.example.org/**', (route) => route.fulfill({ body: 'Returned' }))
  await open(page, consent + '&state=check')
  await page.getByRole('button', { name: 'Allow access' }).click()
  await expect(page).toHaveURL(/reports\.example\.org\/back\?.*state=check.*code=/)
})
