import { expect, test } from 'vitest'
import { controls, query, quote, sorted } from './query'

test('a literal cannot introduce another clause', () => {
  expect(quote('a" OR x = "b\\')).toBe('"a\\" OR x = \\"b\\\\"')
  expect(query({ ...controls({})!, text: 'שלום "and"', assignee: 'me' })).toBe('assignee = currentUser() AND text ~ "שלום \\"and\\""')
})

test('changing sort keeps order words in the search', () => {
  const order = { fields: [{ field: { name: 'key' } }] }
  expect(sorted('text ~ "order by" ORDER BY key', order, 'key')).toBe('text ~ "order by" ORDER BY key DESC')
  expect(sorted('summary ~ "Order by" ORDER BY "Order by date"', order, 'status')).toBe('summary ~ "Order by" ORDER BY status ASC')
  expect(controls({ where: { operator: 'or', clauses: [] } })).toBeUndefined()
})
