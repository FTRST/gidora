import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { open } from './helpers'

const messages = { en, de, he }

/** Adds a workflow of its own: Idea leads to a long name and back, and Rejected is open to all. */
async function newFlow(page: Page) {
  const own = crypto.randomUUID().slice(0, 8)
  const names = ['Idea ' + own, `Waiting ${own} for somebody outside our own team`, 'Rejected ' + own, 'W'.repeat(40) + own]
  const from = (...refs: number[]) => refs.map((n) => ({ fromStatusReference: 'n' + n }))
  const reply = await page.request.post('/rest/api/3/workflows/create', { data: {
    statuses: names.map((name, n) => ({ statusReference: 'n' + n, name, statusCategory: ['TODO', 'IN_PROGRESS', 'DONE', 'DONE'][n] })),
    workflows: [{ name: 'Flow ' + own, statuses: names.map((_, n) => ({ statusReference: 'n' + n })), transitions: [
      { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: 'n0' },
      { id: '1', name: 'Ask', type: 'DIRECTED', links: from(0), toStatusReference: 'n1' },
      { id: '2', name: 'Back', type: 'DIRECTED', links: from(1, 3), toStatusReference: 'n0' },
      { id: '3', name: 'Reject', type: 'GLOBAL', toStatusReference: 'n2' },
      { id: '4', name: 'Finish', type: 'DIRECTED', links: from(1), toStatusReference: 'n3' },
    ] }],
  } })
  expect(reply.status(), await reply.text()).toBe(200)
  return { id: (await reply.json()).workflows[0].id as string, names: names as [string, string, string, string] }
}

test('read the diagram by keyboard and go on in the list', async ({ page }) => {
  const { id, names: [idea, waiting, rejected, wide] } = await newFlow(page)
  await open(page, '/workflows/' + id)
  await expect(page.getByRole('listbox', { name: 'Workflow diagram' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Diagram', exact: true }).click()
  const diagram = page.getByRole('listbox', { name: 'Workflow diagram' })
  await expect(diagram.getByRole('option')).toHaveCount(4)
  const chosen = (name: string) => diagram.getByRole('option', { name, selected: true })
  await expect(chosen(idea)).toHaveAccessibleName(new RegExp(`^${idea} To Do Starting status Can move to: .*${waiting}.*${rejected}`))

  await page.keyboard.press('Tab')
  await expect(chosen(idea)).toBeFocused()
  await page.keyboard.press('End')
  await expect(chosen(wide)).toBeFocused()
  await page.keyboard.press('Home')
  await page.keyboard.press('ArrowDown')
  await expect(chosen(waiting)).toBeFocused()
  await page.keyboard.press('ArrowRight')
  await expect(chosen(rejected)).toBeFocused()
  await expect(chosen(rejected)).toHaveAccessibleName(/Done From any status No moves from here$/)
  await page.keyboard.press('ArrowUp')
  await expect(chosen(waiting)).toBeFocused()

  // One Tab leaves the picture.
  await page.keyboard.press('Tab')
  await expect(page.getByRole('button', { name: 'Show in the list' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { level: 2, name: waiting })).toBeFocused()
  await page.getByRole('button', { name: /^Edit move .*Finish/ }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByLabel('Move name')).toHaveValue('Finish')

  // The picture shows changes before they are saved.
  await dialog.getByLabel('From any status').check()
  await dialog.getByRole('button', { name: 'Apply' }).click()
  await expect(dialog).toBeHidden()
  await expect(diagram.getByRole('option', { name: wide + ' Done From any status' })).toBeVisible()
  await diagram.getByRole('option', { name: new RegExp('^' + rejected) }).click()
  await expect(page.getByText('Chosen:')).toContainText(rejected)
  await expect(page.getByRole('button', { name: /^Edit move .*Finish/ })).toBeVisible()
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`the diagram fits and is accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const { id } = await newFlow(page)
    await open(page, '/workflows/' + id, locale, theme)
    await page.getByRole('button', { name: messages[locale]['diagram.show'], exact: true }).click()
    const options = page.getByRole('option')
    await expect(options).toHaveCount(4)
    await options.last().click()
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    // No text is cut or runs out of its box.
    expect(await options.evaluateAll((all) => all.filter((o) => o.scrollWidth > o.clientWidth || o.scrollHeight > o.clientHeight).length)).toBe(0)
    // The second and third status share a row, which runs the other way in Hebrew.
    const [left, right] = [await options.nth(1).boundingBox(), await options.nth(2).boundingBox()]
    expect(Math.sign(right!.x - left!.x)).toBe(locale === 'he' ? -1 : 1)
  })
}
