import { expect, test } from 'vitest'
import { catalogue, most, read, resolve, standard } from './columns'

const custom = (id: number, kind: string) => ({ id: 'customfield_' + id, name: 'Extra', schema: { type: 'string', custom: 'example:' + kind } })
const all = catalogue([{ id: 'summary', name: 'Summary' }, { id: 'unheard', name: 'Other' }, custom(10001, 'float'), custom(10002, 'textarea')], (key) => key)
const ids = (chosen: string[]) => resolve(chosen, all).map((c) => c.id)

test('columns keep their order and leave out unknown and repeated fields', () => {
  expect(ids(['duedate', 'summary', 'customfield_10001', 'duedate', 'issuekey', 'customfield_9', 'unheard', '__proto__']))
    .toEqual(['duedate', 'summary', 'customfield_10001', 'issuekey'])
})

test('the key and the summary are always there', () => {
  expect(ids([])).toEqual(['issuekey', 'summary'])
  expect(ids(['status', 'summary'])).toEqual(['issuekey', 'status', 'summary'])
})

test('unknown and fixed columns do not count towards the limit', () => {
  const others = [...all.keys()].filter((id) => id !== 'issuekey' && id !== 'summary')
  expect(others.length).toBeGreaterThan(most)
  expect(ids(['unheard', ...others, 'summary', 'issuekey'])).toEqual([...others.slice(0, most), 'summary', 'issuekey'])
})

test('the default shows the custom fields of the query', () => {
  const tree = { orderBy: { fields: [{ field: { name: 'cf[10001]' } }] } }
  expect(standard(tree, ['summary', 'duedate'])).toEqual(['summary', 'duedate', 'customfield_10001'])
  expect(standard(tree, ['customfield_10001', 'summary'])).toEqual(['customfield_10001', 'summary'])
})

test('only fields that JQL can sort by get a sorting name', () => {
  expect(all.get('customfield_10001')?.sort).toBe('cf[10001]')
  expect(all.get('customfield_10002')?.sort).toBeUndefined()
})

test('an empty address is no choice', () => {
  expect(read(undefined)).toBeUndefined()
  expect(read(null)).toBeUndefined()
  expect(read('')).toBeUndefined()
  expect(read(['status', 'summary'])).toEqual(['status', 'summary'])
})
