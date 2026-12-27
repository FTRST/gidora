import { expect, it } from 'vitest'
import { readConfig, tooLong, usualTitle, writeConfig } from './settings'

const usual = { boardId: '', sprint: 'active', status: '', by: 'estimates' as const, days: 90, per: 'week' as const, filterId: '', columns: ['status', 'priority'], rows: 10, field: 'status', values: 10, text: '' }

it('reads settings of any shape', () => {
  for (const value of [undefined, null, 3, 'x', [], {}, { filterId: {}, columns: 'x', rows: '5', field: 7, values: null, text: [] }, { filterId: '1; x', rows: 0, values: -1 }]) {
    expect(readConfig(value)).toEqual(usual)
  }
})

it('keeps what is right and stays within the limits', () => {
  expect(readConfig({ filterId: 10000, columns: ['summary', 'labels', 4, 'labels'], rows: 5000, values: 7.5, field: 'cf[10001]', text: 'Hello' }))
    .toEqual({ ...usual, filterId: '10000', columns: ['labels'], rows: 50, values: 7, field: 'cf[10001]', text: 'Hello' })
  expect(readConfig({ columns: Array.from({ length: 30 }, (_, i) => `customfield_${i}`) }).columns).toHaveLength(10)
  expect(readConfig({ columns: [] }).columns).toEqual([])
})

it('writes only what a gadget uses', () => {
  const config = { ...usual, filterId: '5', text: 'x' }
  expect(writeConfig('gidora:filter-results', config)).toEqual({ filterId: '5', columns: ['status', 'priority'], rows: 10 })
  expect(writeConfig('gidora:field-counts', { ...config, filterId: '' })).toEqual({ field: 'status', values: 10 })
  expect(writeConfig('gidora:text', config)).toEqual({ text: 'x' })
})

it('measures bytes, not characters', () => {
  expect(tooLong({ text: 'a'.repeat(32000) })).toBe(false)
  expect(tooLong({ text: 'ä'.repeat(17000) })).toBe(true)
})

it('translates only titles that nobody chose', () => {
  expect(usualTitle('gidora:text', 'Text')).toBe('dashboard.text')
  expect(usualTitle('gidora:my-issues', 'Text')).toBeUndefined()
})

it('keeps only the choices for the selected report', () => {
  const config = readConfig({ boardId: 8, filterId: 9, sprint: 10, by: 'issues', per: 'day', days: 30, status: '12' })
  expect(writeConfig('gidora:sprint-burndown', config)).toEqual({ boardId: '8', sprint: '10', by: 'issues' })
  expect(writeConfig('gidora:velocity', config)).toEqual({ boardId: '8', by: 'issues' })
  expect(writeConfig('gidora:status-history', config)).toEqual({ boardId: '8', days: 30, status: '12' })
  expect(writeConfig('gidora:created-finished', config)).toEqual({ filterId: '9', days: 30, per: 'day' })
  expect(readConfig({ boardId: [7], sprint: 'bad', status: 'name:Private', days: 401, by: {}, per: 1 })).toEqual(usual)
  expect(readConfig({ sprint: 'last' }).sprint).toBe('last')
})
