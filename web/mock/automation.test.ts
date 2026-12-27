// @vitest-environment node
import { beforeEach, expect, it } from 'vitest'
import { createMockServer } from './server.ts'

let handle: ReturnType<typeof createMockServer>
beforeEach(() => { handle = createMockServer() })
async function call(method: string, path: string, body?: unknown) {
  const response = await handle(new Request(`http://localhost${path}`, { method, ...(body !== undefined && { body: JSON.stringify(body) }) }))
  const text = await response.text()
  return { status: response.status, body: text ? JSON.parse(text) : undefined }
}
const rules = '/rest/gidora/1/project/DEMO/rule'
const comment = { ruleKey: 'gidora:comment', parameters: { text: 'Hello' } }
const label = { ruleKey: 'system:update-field', parameters: { field: 'labels', mode: 'append', value: 'x' } }
const rule = { name: 'Label', event: 'created', jql: '', actions: [label] }

it('names what is wrong with a rule', async () => {
  for (const [change, field] of [
    [{ name: ' ' }, 'name'], [{ event: 'closed' }, 'event'], [{ jql: 'project =' }, 'jql'], [{ actions: [] }, 'actions'],
    [{ actions: [{ ruleKey: 'gidora:move', parameters: { statusId: '99' } }] }, 'actions'],
    [{ actions: [{ ruleKey: 'gidora:comment', parameters: { text: ' ' } }] }, 'actions'],
    [{ actions: [{ ruleKey: 'system:change-assignee', parameters: { type: 'to-current-user' } }] }, 'actions'],
    [{ actions: [{ ...label, parameters: { ...label.parameters, value: '' } }] }, 'actions'],
  ] as const) {
    const reply = await call('POST', rules, { ...rule, ...change })
    expect(reply.status, JSON.stringify(change)).toBe(400)
    expect(Object.keys(reply.body.errors)).toEqual([field])
  }
})

it('changes one version, turns a rule off and on, and deletes it', async () => {
  const made = await call('POST', rules, rule)
  expect(made).toMatchObject({ status: 201, body: { active: true, version: 1, person: { accountId: 'user-ada' } } })
  const one = `${rules}/${made.body.id}`
  expect((await call('PUT', one, { version: 1, active: false })).body).toMatchObject({ active: false, version: 2 })
  expect((await call('PUT', one, { version: 1, name: 'Late' })).status).toBe(409)
  expect((await call('DELETE', one)).status).toBe(204)
  expect((await call('GET', one)).status).toBe(404)
  // The one that the server stopped needs an action that works.
  expect((await call('PUT', `${rules}/2`, { version: 1, active: true })).status).toBe(400)
  const repaired = (await call('PUT', `${rules}/2`, { version: 1, active: true, actions: [comment] })).body
  expect(repaired).toMatchObject({ active: true })
  expect(repaired).not.toHaveProperty('stopped')
})

it('tries a rule without changing anything', async () => {
  const { body: { id } } = await call('POST', rules, { ...rule, jql: 'labels = urgent', actions: [label, comment] })
  const issue = '/rest/api/3/issue/DEMO-2'
  const before = await call('GET', issue)
  const tried = (await call('POST', `${rules}/${id}/try`, { issue: 'DEMO-2' })).body
  expect(tried).toMatchObject({ matches: true, comments: 1, changes: [{ field: 'labels', toString: 'checkout urgent x' }] })
  expect((await call('GET', issue)).body).toEqual(before.body)
  expect((await call('POST', `${rules}/${id}/try`, { issue: 'DEMO-1' })).body).toEqual({ matches: false, comments: 0, changes: [] })
  expect((await call('POST', `${rules}/${id}/try`, { issue: 'LANG-1' })).status).toBe(404)
})

it('keeps rules from people who don’t administer the project', async () => {
  await call('POST', '/rest/gidora/1/session', { email: 'mei@example.com', password: 'any' })
  for (const path of [rules, `${rules}/1`, `${rules}/1/runs`]) expect((await call('GET', path)).status).toBe(403)
})
