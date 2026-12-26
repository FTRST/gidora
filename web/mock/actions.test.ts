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
const issue = '/rest/api/3/issue/DEMO-1'
const update = (field: string, mode: string, value: string) => ({ ruleKey: 'system:update-field', parameters: { field, mode, value } })
const assign = (type: string, accountId = '') => ({ ruleKey: 'system:change-assignee', parameters: { type, accountId } })
const create = (name: string, ship: object[], start: object[] = []) => call('POST', '/rest/api/3/workflows/create', { workflows: [{
  name, statuses: ['1', '2', '3'].map((statusReference) => ({ statusReference })),
  transitions: [
    { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: '1', actions: start },
    { id: '1', name: 'Back', type: 'GLOBAL', toStatusReference: '1' },
    { id: '2', name: 'Begin', type: 'GLOBAL', toStatusReference: '2' },
    { id: '3', name: 'Ship', type: 'GLOBAL', toStatusReference: '3', actions: ship },
  ],
}] })
async function use(name: string, ship: object[], start: object[] = []) {
  const made = await create(name, ship, start)
  expect(made.status, JSON.stringify(made.body)).toBe(200)
  expect((await call('PUT', '/rest/gidora/1/project/DEMO/workflow', { workflowId: made.body.workflows[0].id })).status).toBe(204)
}
const move = async (id: string) => expect((await call('POST', issue + '/transitions', { transition: { id } })).status).toBe(204)
async function addField(kind: string) {
  const id = (await call('POST', '/rest/api/3/field', { name: 'Extra', type: 'com.atlassian.jira.plugin.system.customfieldtypes:' + kind })).body.id as string
  return { id, options: `/rest/api/3/field/${id}/context/${id.slice(12)}/option` }
}

it('does what a move lists, in order and as one change', async () => {
  const { accountId } = (await call('GET', '/rest/api/3/myself')).body
  const text = await addField('textarea')
  await use('Flow', [assign('to-unassigned'), assign('to-current-user'), update('labels', 'replace', 'a'), update('labels', 'append', 'b a'),
    update('priority', 'replace', '1'), update(text.id, 'append', 'One\n\nTwo')])
  await move('1').catch(() => {})
  const total = (await call('GET', issue + '/changelog')).body.total
  await move('3')
  const { fields } = (await call('GET', issue)).body
  expect(fields.assignee.accountId).toBe(accountId)
  expect(fields.labels).toEqual(['a', 'b'])
  expect(fields.priority.id).toBe('1')
  expect(fields[text.id].content).toHaveLength(2)
  expect((await call('GET', issue + '/changelog')).body.total).toBe(total + 1)
})

it('refuses actions that could never work and names the move', async () => {
  const number = await addField('float')
  for (const action of [assign('to-lead'), assign('to-selected-user', 'nobody'), update('status', 'replace', '1'), update('priority', 'append', '1'), update('priority', 'replace', ''),
    update('labels', 'append', ''), update('duedate', 'replace', 'soon'), update(number.id, 'replace', 'many'), update('customfield_1', 'replace', 'x'), { ruleKey: 'system:trigger-webhook' }]) {
    const reply = await create('Bad', [action])
    expect(reply.status, JSON.stringify(action)).toBe(400)
    expect(reply.body.errorMessages[0]).toMatch(/^Actions of the move "Ship": /)
  }
})

it('skips what is stale and protects what it names', async () => {
  const choice = await addField('multiselect')
  const [red, blue] = (await call('POST', choice.options, { options: [{ value: 'Red' }, { value: 'Blue' }] })).body.options
  await use('Colours', [update(choice.id, 'replace', `${red.id}, ${blue.id}`), update('labels', 'append', 'moved')])
  await call('PUT', choice.options, { options: [{ id: red.id, disabled: true }] })
  await move('3')
  const { fields } = (await call('GET', issue)).body
  expect(fields[choice.id].map((o: { id: string }) => o.id)).toEqual([blue.id])
  expect(fields.labels).toContain('moved')
  const refused = await call('DELETE', `${choice.options}/${red.id}`)
  expect(refused.status).toBe(409)
  expect(refused.body.errorMessages[0]).toContain('Colours')
  expect((await call('POST', `/rest/api/3/field/${choice.id}/trash`)).status).toBe(200)
  expect((await call('DELETE', `/rest/api/3/field/${choice.id}`)).status).toBe(409)
  await move('1')
  await move('3')
})

it('runs the actions of the first move on a new issue', async () => {
  const { accountId } = (await call('GET', '/rest/api/3/myself')).body
  await use('Start', [], [assign('to-selected-user', accountId), update('labels', 'append', 'new')])
  const made = await call('POST', '/rest/api/3/issue', { fields: { project: { key: 'DEMO' }, issuetype: { id: '1' }, summary: 'One' } })
  const { fields } = (await call('GET', '/rest/api/3/issue/' + made.body.key)).body
  expect(fields.assignee.accountId).toBe(accountId)
  expect(fields.labels).toEqual(['new'])
})
