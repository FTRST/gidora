import { expect, it } from 'vitest'
import { period, statusKey, weeks } from './progress'

// Noon where the reader is, so that the day is the same in every time zone.
const at = (year: number, month: number, day: number) => new Date(year, month - 1, day, 12)

it('goes back a number of days, today included', () => {
  expect(period(30, 'day', at(2027, 1, 31))).toMatchObject({ from: '2027-01-02', to: '2027-01-31' })
  expect(period(365, 'day', at(2028, 3, 1))).toMatchObject({ from: '2027-03-03', to: '2028-03-01' })
})

it('begins with a Monday for weeks', () => {
  // January 2 is a Saturday, and January 4 a Monday.
  expect(period(30, 'week', at(2027, 1, 31)).from).toBe('2026-12-28')
  expect(period(28, 'week', at(2027, 1, 31)).from).toBe('2027-01-04')
  expect(period(29, 'week', at(2027, 1, 31)).from).toBe('2026-12-28')
})

it('adds up weeks', () => {
  const days = Array.from({ length: 10 }, (_, n) => ({ day: `2027-01-${String(n + 4).padStart(2, '0')}`, created: 1, finished: n }))
  expect(weeks(days)).toEqual([{ day: '2027-01-04', created: 7, finished: 21 }, { day: '2027-01-11', created: 3, finished: 24 }])
  expect(weeks([])).toEqual([])
})

it('tells statuses apart', () => {
  expect(statusKey({ id: '3', name: 'Done', counts: [] })).toBe('3')
  expect(statusKey({ name: '3', counts: [] })).toBe('name:3')
})
