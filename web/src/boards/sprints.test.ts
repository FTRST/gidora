import { expect, it } from 'vitest'
import { endOf, startOf, suggestedEnd, toDay } from './sprints'

it('keeps the chosen days, whatever the time zone', () => {
  expect(toDay(startOf('2027-01-04'))).toBe('2027-01-04')
  expect(toDay(endOf('2027-01-04'))).toBe('2027-01-04')
  expect(endOf('2027-01-04') > startOf('2027-01-04')).toBe(true)
  expect(toDay(undefined)).toBe('')
})

it('suggests the planned end, or two weeks if that is over', () => {
  const now = new Date(2027, 0, 25, 12)
  expect(suggestedEnd(endOf('2027-01-29'), now)).toBe('2027-01-29')
  expect(suggestedEnd(endOf('2027-01-20'), now)).toBe('2027-02-08')
  expect(suggestedEnd(undefined, now)).toBe('2027-02-08')
})
