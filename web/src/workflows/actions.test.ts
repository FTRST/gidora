import { describe, expect, it } from 'vitest'
import { actionPeople, fits, kindIn, readActions, toAction, toDraft, type Action, type ActionNames } from './actions'

const field = (key: string, kind: string, options?: string[]) =>
  ({ key, name: key, kind, trashed: false, options: options?.map((id) => ({ id, value: id, disabled: false })) })
const names: ActionNames = {
  fields: [field('number', 'float'), field('when', 'datetime'), field('colours', 'multiselect', ['1', '2']), field('team', 'multiuserpicker'), field('notes', 'textarea')],
  priorities: [], people: {},
}
const update = (name: string, mode: string, value: string) => ({ ruleKey: 'system:update-field', parameters: { field: name, mode, value } })

it('writes each kind of value as text and reads it back', () => {
  const all: Action[] = [
    { ruleKey: 'system:change-assignee', parameters: { type: 'to-selected-user', accountId: 'mei' } },
    { ruleKey: 'system:change-assignee', parameters: { type: 'to-current-user' } },
    { ruleKey: 'system:change-assignee', parameters: { type: 'to-unassigned' } },
    update('labels', 'append', 'a b'), update('priority', 'replace', '1'), update('duedate', 'replace', ''), update('description', 'append', 'One\n\nTwo'),
    update('number', 'replace', '2.5'), update('colours', 'append', '2,1'), update('team', 'replace', 'mei,noam'), update('notes', 'append', 'More'),
    update('when', 'replace', '2027-01-31T08:00:00.000Z'),
  ]
  for (const action of all) {
    const draft = toDraft(action, names, (_, id) => id)
    expect(toAction(draft, names, 'en', action.parameters.value)).toEqual({ action })
  }
  expect(toAction({ what: 'replace', field: 'number', value: '2,5' }, names, 'de').action?.parameters.value).toBe('2.5')
})

it('names what is wrong with a value', () => {
  const error = (name: string, value: string | []) => toAction({ what: 'replace', field: name, value }, names, 'en').error
  expect(error('summary', ' ')).toBe('issue.summaryMissing')
  expect(error('summary', 'x'.repeat(256))).toBe('issue.summaryTooLong')
  expect(error('labels', 'x'.repeat(256))).toBe('issue.labelTooLong')
  expect(error('number', 'many')).toBe('custom.number')
  expect(error('colours', [])).toBe('actions.valueMissing')
  expect(error('team', [])).toBe('groups.choose')
  expect(toAction({ what: 'person', field: '', value: [] }, names, 'en').error).toBe('groups.choose')
})

it('offers only what a field can take', () => {
  expect(['labels', 'priority', 'float', 'multiselect'].filter((kind) => fits('append', kind))).toEqual(['labels', 'multiselect'])
  expect(['labels', 'priority', 'summary', 'float'].filter((kind) => fits('clear', kind))).toEqual(['labels', 'float'])
})

it('finds the people that actions name', () => {
  const list = readActions([{ id: null, ruleKey: 'system:change-assignee', parameters: { type: 'to-selected-user', accountId: 'ada' } },
    update('team', 'append', 'mei,noam'), update('labels', 'append', 'x')])
  expect(list?.[0]).not.toHaveProperty('id')
  expect(actionPeople(list, (key) => kindIn(names, key))).toEqual(['ada', 'mei', 'noam'])
  expect(readActions([])).toBeUndefined()
})

describe('automation rules', () => {
  const rule = { ...names, rule: { statuses: [{ id: '3', name: 'Review' }], assignable: [], core: ['summary'] } }
  it('reads and writes moves and comments', () => {
    const all: Action[] = [{ ruleKey: 'gidora:move', parameters: { statusId: '3' } }, { ruleKey: 'gidora:comment', parameters: { text: 'One\n\nTwo' } }]
    for (const action of all) {
      expect(toAction(toDraft(action, rule, (_, id) => id), rule, 'en')).toEqual({ action })
    }
  })
  it('names what is wrong with them', () => {
    const error = (what: 'move' | 'comment', value: string) => toAction({ what, field: '', value }, rule, 'en').error
    expect(error('move', '')).toBe('automation.chooseStatus')
    expect(error('comment', ' ')).toBe('comment.missing')
    expect(error('comment', '🙂'.repeat(10_000))).toBeUndefined()
    expect(error('comment', 'x'.repeat(10_001))).toBe('automation.textTooLong')
  })
  it('limits the length only for rules', () => {
    const long = { what: 'append', field: 'notes', value: 'x'.repeat(10_001) } as const
    expect(toAction(long, rule, 'en').error).toBe('automation.textTooLong')
    expect(toAction(long, names, 'en').error).toBeUndefined()
  })
})
