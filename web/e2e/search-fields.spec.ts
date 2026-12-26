import AxeBuilder from '@axe-core/playwright'
import { expect, test } from '@playwright/test'
import { newIssue, open } from './helpers'

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`custom search results in ${locale}, ${theme} fit and pass accessibility checks`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const request = page.request
    const key = await newIssue(request)
    const path = '/rest/api/3/field'
    const ids: string[] = []
    const names = ['Short note', 'Cost', 'First', 'Second', 'Third', 'Fourth'].map(n => n + ' ' + key)
    try {
      for (const name of names) {
        const kind = ids.length ? 'float' : 'textfield'
        const reply = await request.post(path, { data: { name, type: 'com.atlassian.jira.plugin.system.customfieldtypes:' + kind } })
        expect(reply.status()).toBe(201)
        ids.push((await reply.json()).id)
      }
      const note = 'Hello ' + 'x'.repeat(200)
      const fields = { [ids[0]!]: note, [ids[1]!]: 12 }
      expect((await request.put('/rest/api/3/issue/' + key, { data: { fields } })).ok()).toBe(true)
      const refs = ids.map(id => 'cf[' + id.split('_')[1] + ']')
      const jql = `key = ${key} AND "${names[0]}" ~ hello AND ${refs[1]} > 2 AND ${refs[1]} < 12.0000000000000001 ORDER BY ${refs.join(', ')}`
      await open(page, '/search?jql=' + encodeURIComponent(jql), locale, theme)
      await expect(page.getByText(note, { exact: true }).filter({ visible: true })).toBeVisible()
      for (const name of names.slice(0, 5)) await expect(page.getByText(name, { exact: true }).filter({ visible: true })).toBeVisible()
      await expect(page.getByText(names[5]!, { exact: true })).toHaveCount(0)
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
      if (!isMobile) {
        // So many columns show cards. A table has headings to sort by.
        await open(page, `/search?jql=${encodeURIComponent(jql)}&columns=issuekey,summary,${ids[1]}`, locale, theme)
        const cost = page.getByRole('button', { name: names[1]!, exact: true })
        await cost.click()
        await expect(cost).toBeFocused()
        await expect(page.getByRole('columnheader', { name: names[1]! })).toHaveAttribute('aria-sort', 'ascending')
      }
    } finally {
      for (const id of ids) {
        await request.post(path + '/' + id + '/trash')
        await request.delete(path + '/' + id, { maxRedirects: 0 })
      }
    }
  })
}
