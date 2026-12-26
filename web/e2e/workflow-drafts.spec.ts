import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import de from '../src/locales/de.json' with { type: 'json' }
import en from '../src/locales/en.json' with { type: 'json' }
import he from '../src/locales/he.json' with { type: 'json' }
import { newIssue, open } from './helpers'

const messages = { en, de, he }
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const said = (page: Page, text: string) => page.locator('main').getByRole('status').filter({ hasText: text })
const row = (page: Page, status: string) => page.locator('main ol > li').filter({ has: page.getByRole('heading', { name: status }) })
const drafts = async (page: Page) => (await (await page.request.get('/rest/gidora/1/workflow-drafts')).json()) as { workflowId: string; revision: string }[]

/** Adds a workflow from To Do to a status that no other test uses. */
async function newFlow(page: Page) {
  const status = 'Own ' + crypto.randomUUID().slice(0, 8)
  const reply = await page.request.post('/rest/api/3/workflows/create', { data: {
    statuses: [{ statusReference: 'own', name: status, statusCategory: 'DONE' }],
    workflows: [{ name: 'Flow ' + status, statuses: [{ statusReference: '1' }, { statusReference: 'own' }], transitions: [
      { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: '1' },
      { id: '1', name: 'Finish', type: 'GLOBAL', toStatusReference: 'own' },
      { id: '2', name: 'Reopen', type: 'DIRECTED', links: [{ fromStatusReference: 'own' }], toStatusReference: '1' },
    ] }],
  } })
  expect(reply.status(), await reply.text()).toBe(200)
  const { workflows: [flow], statuses } = await reply.json()
  return { id: flow.id as string, name: flow.name as string, status, statusId: statuses.find((s: { name: string }) => s.name === status).id as string }
}
/** Someone else publishes the same workflow again. */
async function publishAgain(page: Page, id: string) {
  const { workflows: [flow] } = await (await page.request.post('/rest/api/3/workflows', { data: { workflowIds: [id] } })).json()
  const { version, statuses, transitions } = flow
  const reply = await page.request.post('/rest/api/3/workflows/update', { data: { workflows: [{ id, version, statuses, transitions }] } })
  expect(reply.status(), await reply.text()).toBe(200)
}

test('prepare a draft, come back later and publish it', async ({ page }) => {
  const { id, name, status } = await newFlow(page)
  const issue = await newIssue(page.request)
  const key = issue.split('-')[0]!
  expect((await page.request.put(`/rest/gidora/1/project/${key}/workflow`, { data: { workflowId: id, statusMappings: [] } })).status()).toBe(204)
  const added = 'New ' + crypto.randomUUID().slice(0, 8)
  await open(page, '/workflows/' + id)
  await button(page, 'Add status').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Status name').fill(added)
  await dialog.getByRole('button', { name: 'Apply' }).click()
  await button(page, 'Save as draft').click()
  await expect(page).toHaveURL(new RegExp(`/workflows/${id}/draft$`))
  await expect(said(page, 'Draft saved')).toBeVisible()
  await expect(page.getByText(/This is a draft/)).toBeVisible()
  await expect(row(page, added)).toBeVisible()

  // Nobody else notices.
  const names = async () => (await (await page.request.get('/rest/api/3/issue/' + issue + '/transitions')).json()).transitions.map((m: { name: string }) => m.name)
  expect(await names()).toEqual(['Finish'])

  await page.goto('/workflows')
  await page.locator('main li').filter({ has: page.getByRole('link', { name, exact: true }) }).getByRole('link', { name: /^Draft last changed by/ }).click()
  await expect(row(page, added)).toBeVisible()
  // A second new status must not be taken for the first one.
  await button(page, 'Add status').click()
  await dialog.getByLabel('Status name').fill(added + ' too')
  await dialog.getByRole('button', { name: 'Apply' }).click()
  await page.locator('main ol > li').first().getByRole('button', { name: 'Remove status' }).click()
  await button(page, 'Publish').click()
  const replacement = page.getByLabel(/Replacement for/)
  await expect(replacement).toBeFocused()
  await replacement.selectOption({ label: added })
  await button(page, 'Publish').click()
  await expect(said(page, 'Published')).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`/workflows/${id}$`))
  await expect(page.locator('main ol > li').getByRole('heading', { level: 2 })).toHaveText([status, added, added + ' too'])
  const reply = await page.request.get('/rest/api/3/issue/' + issue)
  expect((await reply.json()).fields.status.name).toBe(added)
  expect((await drafts(page)).some((d) => d.workflowId === id)).toBe(false)
})

test('repair a draft that has become stale', async ({ page }) => {
  const { id, status, statusId } = await newFlow(page)
  await open(page, '/workflows/' + id)
  await row(page, status).getByRole('button', { name: 'Edit status' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Status name').fill(status + ' mine')
  await dialog.getByRole('button', { name: 'Apply' }).click()
  await button(page, 'Save as draft').click()
  await expect(said(page, 'Draft saved')).toBeVisible()
  await publishAgain(page, id)
  expect((await page.request.put('/rest/api/3/statuses', { data: { statuses: [{ id: statusId, name: status + ' theirs', statusCategory: 'DONE' }] } })).status()).toBe(204)

  await page.reload()
  await expect(page.getByText(/has changed since this draft was started/)).toBeVisible()
  await button(page, 'Keep this draft').click()
  await expect(page.getByText(/has changed since this draft was started/)).toHaveCount(0)
  await button(page, 'Publish').click()
  await expect(page.getByText('Repair this before publishing:')).toBeVisible()
  await button(page, 'Use the current status').click()
  await expect(page.getByRole('heading', { level: 2, name: status + ' theirs' })).toBeFocused()
  await button(page, 'Publish').click()
  await expect(said(page, 'Published')).toBeVisible()
})

test('two administrators, and a draft that is discarded', async ({ page }) => {
  const { id, status } = await newFlow(page)
  await open(page, '/workflows/' + id)
  await row(page, status).getByRole('button', { name: 'Make starting status' }).click()
  // After a conflict, the work can still become a draft.
  await publishAgain(page, id)
  await button(page, 'Save').click()
  await expect(page.getByText(/Someone else changed this workflow/)).toBeVisible()
  await button(page, 'Save as draft').click()
  await expect(said(page, 'Draft saved')).toBeVisible()
  await expect(page.getByText(/has changed since this draft was started/)).toBeVisible()

  const { revision } = (await drafts(page)).find((d) => d.workflowId === id)!
  const { workflows: [flow], statuses } = await (await page.request.post('/rest/api/3/workflows', { data: { workflowIds: [id] } })).json()
  const theirs = await page.request.put(`/rest/gidora/1/workflow/${id}/draft`, { data: {
    revision, transitions: flow.transitions, statuses: statuses.map((s: { id: string; name: string; description: string; statusCategory: string }) => {
      const seen = { name: s.name, description: s.description, statusCategory: s.statusCategory }
      return { statusReference: s.id, ...seen, seen }
    }),
  } })
  expect(theirs.status(), await theirs.text()).toBe(200)
  await page.locator('main ol > li').last().getByRole('button', { name: 'Move up' }).click()
  await button(page, 'Save draft').click()
  await expect(page.getByText(/Someone else started, changed or removed a draft/)).toBeVisible()
  await button(page, 'Reload').click()
  await expect(row(page, status).getByRole('button', { name: 'Make starting status' })).toBeVisible()

  await button(page, 'Discard draft').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Discard draft' }).click()
  await expect(said(page, 'Draft discarded')).toBeVisible()
  await expect(button(page, 'Save as draft')).toBeVisible()
  await page.goto(`/workflows/${id}/draft`)
  await expect(said(page, 'There is no draft any more')).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`/workflows/${id}$`))
})

for (const [locale, theme] of [['en', 'dark'], ['de', 'light'], ['he', 'light']] as const) {
  test(`drafts fit and are accessible in ${locale}, ${theme}`, async ({ page, isMobile }) => {
    if (isMobile) await page.setViewportSize({ width: 320, height: 640 })
    const check = async () => {
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
    }
    const text = messages[locale]
    const { id, status } = await newFlow(page)
    await open(page, '/workflows/' + id, locale, theme)
    await row(page, status).getByRole('button', { name: text['workflow.editStatus'] }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('textbox').fill('W'.repeat(40) + status)
    await dialog.getByRole('button', { name: text['workflow.apply'] }).click()
    await button(page, text['draft.saveAs']).click()
    await expect(said(page, text['draft.saved'])).toBeVisible()
    await publishAgain(page, id)
    // The name is taken now.
    expect((await page.request.post('/rest/api/3/statuses', { data: { scope: { type: 'GLOBAL' }, statuses: [{ name: 'W'.repeat(40) + status, statusCategory: 'DONE' }] } })).status()).toBe(200)
    await page.reload()
    await expect(page.getByText(text['draft.problems'])).toBeVisible()
    await check()
    await button(page, text['draft.discard']).click()
    await expect(dialog).toBeVisible()
    await check()
    await dialog.getByRole('button', { name: text['action.cancel'] }).click()
    await page.getByRole('link', { name: text['draft.showPublished'] }).click()
    await expect(page.getByRole('link', { name: text['draft.open'] })).toBeVisible()
    await check()
    await page.goto('/workflows')
    await expect(page.getByRole('link', { name: 'Flow ' + status, exact: true })).toBeVisible()
    await check()
  })
}
