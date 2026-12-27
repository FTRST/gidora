import { expect, test } from 'vitest'
import { linkText, openBlockers, otherEnd } from './links'

const issue = (key: string, category: string) => ({ key, fields: { status: { statusCategory: { key: category } } } })
const type = (id: string) => ({ id, name: 'Stops', outward: 'stops', inward: 'waits for' })
const link = (id: string, ends: object) => ({ id: '1', self: '', type: type(id), ...ends })

test('names only unfinished issues that block this one, whatever the type is called', () => {
  const links = [
    link('1', { inwardIssue: issue('A-1', 'new') }), link('1', { inwardIssue: issue('A-2', 'done') }),
    link('1', { outwardIssue: issue('A-3', 'new') }), link('10000', { inwardIssue: issue('A-4', 'new') }),
    link('1', { inwardIssue: issue('A-5', 'indeterminate') }),
  ]
  expect(openBlockers(links).map((i) => i.key)).toEqual(['A-1', 'A-5'])
  expect(openBlockers(undefined)).toEqual([])
  expect([linkText(links[0]!), linkText(links[2]!)]).toEqual(['waits for', 'stops'])
  expect(otherEnd(links[2]!).key).toBe('A-3')
})
