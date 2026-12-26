import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

for (const [locale, theme, label] of [['en', 'dark', 'Files'], ['de', 'light', 'Dateien'], ['he', 'light', 'קבצים']] as const) {
  test(`search by files in ${locale}, ${theme} fits and passes accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const key = await newIssue(page.request)
    const upload = await page.request.post(`/rest/api/3/issue/${key}/attachments`, {
      multipart: { file: { name: 'log.txt', mimeType: 'text/plain', buffer: Buffer.from('ok') } },
    })
    expect(upload.status()).toBe(200)
    const project = `project = "${key.split('-')[0]}"`
    const jql = project + ' AND attachments IS NOT EMPTY ORDER BY key DESC'
    await open(page, '/search?jql=' + encodeURIComponent(jql), locale, theme)
    const result = page.getByRole('link', { name: new RegExp(key) })
    await expect(result).toBeVisible()
    if (isMobile) await page.locator('main button[aria-expanded]').last().click()
    const files = page.getByRole('combobox', { name: label, exact: true })
    await expect(files).toHaveValue('present')
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

    if (locale === 'en') {
      await files.selectOption({ label: 'Without files' })
      await expect(page.getByText('No matching issues')).toBeVisible()
      await page.reload()
      if (isMobile) await page.getByRole('button', { name: 'Filters (2)' }).click()
      await expect(files).toHaveValue('empty')
      await files.selectOption({ label: 'Any' })
      await expect(result).toBeVisible()
      expect(new URL(page.url()).searchParams.get('jql')).toBe(project + ' ORDER BY key DESC')
      await files.selectOption({ label: 'With files' })
      await expect.poll(() => new URL(page.url()).searchParams.get('jql')).toBe(jql)
    }
  })
}
