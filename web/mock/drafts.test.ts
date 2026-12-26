import { beforeEach, expect, it } from 'vitest'
import { createMockServer } from './server.ts'

let handle = createMockServer()
beforeEach(() => { handle = createMockServer() })
async function call(method: string, path: string, body?: unknown) {
  const reply = await handle(new Request('http://localhost' + path, { method, body: body === undefined ? undefined : JSON.stringify(body) }))
  const text = await reply.text()
  return { status: reply.status, body: text ? JSON.parse(text) : undefined }
}
const id = '00000000-0000-4000-8000-000000000001'
const path = `/rest/gidora/1/workflow/${id}/draft`
const seen = { name: 'Done', description: '', statusCategory: 'DONE' }
const start = { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: 'new-1' }
const change = {
  baseVersion: 1, transitions: [start, { id: '1', name: 'Ship', type: 'GLOBAL', toStatusReference: '3' }],
  statuses: [{ statusReference: 'new-1', name: 'Review', statusCategory: 'TODO' }, { statusReference: '3', ...seen, name: 'Shipped', seen }],
}
const drafts = async () => (await call('GET', '/rest/gidora/1/workflow-drafts')).body
const published = async () => (await call('POST', '/rest/api/3/workflows', { workflowIds: [id] })).body

it('publishes a draft at once, and only with replacements', async () => {
  const before = await published()
  const first = (await call('PUT', path, change)).body
  expect(first).toMatchObject({ baseVersion: 1, changedBy: { accountId: 'user-ada' }, problems: [] })
  expect(await published()).toEqual(before)
  expect((await call('PUT', path, change)).status).toBe(409)
  expect((await call('POST', path + '/publish', { revision: first.revision })).status).toBe(400)
  expect(await published()).toEqual(before)
  const statusMappings = ['1', '2'].map((oldStatusReference) => ({ oldStatusReference, newStatusReference: 'new-1' }))
  const { revision } = (await call('PUT', path, { ...change, revision: first.revision, statusMappings })).body
  expect((await call('POST', path + '/publish', { revision: first.revision })).status).toBe(409)
  expect((await call('POST', path + '/publish', { revision })).status).toBe(204)
  expect((await published()).workflows[0].version.versionNumber).toBe(2)
  expect((await call('GET', '/rest/api/3/statuses?id=3')).body[0].name).toBe('Shipped')
  expect(await drafts()).toEqual([])
})

it('says what has become stale', async () => {
  await call('PUT', path, change)
  await call('PUT', '/rest/api/3/statuses', { statuses: [{ id: '3', name: 'Sent', statusCategory: 'DONE' }] })
  await call('POST', '/rest/api/3/statuses', { scope: { type: 'GLOBAL' }, statuses: [{ name: 'review', statusCategory: 'DONE' }] })
  await call('PUT', `/rest/gidora/1/workflow/${id}/name`, { name: 'Usual', version: 1 })
  const [draft] = await drafts()
  expect(draft.baseVersion).toBe(2)
  expect(draft.problems).toEqual([{ type: 'statusName', statusReference: 'new-1' }, { type: 'statusChanged', statusReference: '3' }])
  expect((await call('POST', path + '/publish', { revision: draft.revision })).status).toBe(400)
  expect((await call('DELETE', `${path}?revision=${draft.revision}`)).status).toBe(204)
  expect((await call('DELETE', `${path}?revision=${draft.revision}`)).status).toBe(404)
})

it('is only for server administrators', async () => {
  await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
  expect((await call('GET', '/rest/gidora/1/workflow-drafts')).status).toBe(403)
  expect((await call('PUT', path, change)).status).toBe(403)
})
