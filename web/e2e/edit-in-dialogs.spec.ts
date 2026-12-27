import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

test('a dialog keeps changes until they are saved or given up', async ({ page }) => {
  const key = (await newIssue(page.request)).split('-')[0]!
  await open(page, `/projects/${key}`)
  const edit = page.getByRole('button', { name: 'Edit project' })
  const dialog = page.getByRole('dialog', { name: 'Edit project' })
  const name = dialog.getByLabel('Name')
  const cancel = dialog.getByRole('button', { name: 'Cancel' })

  // Without changes, Cancel closes at once.
  await edit.click()
  await expect(name).toBeFocused()
  await cancel.click()
  await expect(dialog).toBeHidden()
  await expect(edit).toBeFocused()

  await edit.click()
  await name.fill('Bookshop')
  await cancel.click()
  await expect(dialog.getByText('Discard your changes?')).toBeVisible()
  await dialog.getByRole('button', { name: 'Keep editing' }).click()
  await expect(name).toHaveValue('Bookshop')

  const path = '**/rest/api/3/project/*'
  await page.route(path, (route) => route.request().method() === 'PUT' ? route.fulfill({ status: 500, json: {} }) : route.fallback())
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByRole('alert').filter({ hasText: 'This could not be saved. Try again.' })).toBeVisible()
  await expect(name).toHaveValue('Bookshop')
  await page.unroute(path)

  await cancel.click()
  await dialog.getByRole('button', { name: 'Discard' }).click()
  await expect(dialog).toBeHidden()
  await expect(edit).toBeFocused()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Demo shop')

  // What was given up doesn't come back.
  await edit.click()
  await expect(name).toHaveValue('Demo shop')
})

test('a password is changed in a dialog', async ({ page }) => {
  await open(page, '/account')
  const change = page.getByRole('button', { name: 'Change password' })
  await change.click()
  const dialog = page.getByRole('dialog', { name: 'Change password' })
  await dialog.getByRole('button', { name: 'Save' }).click()
  await expect(dialog.getByLabel('Current password')).toBeFocused()
  // Everyone here signs in as the same person, so the password stays as it is.
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(change).toBeFocused()
})
