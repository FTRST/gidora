import { expect, it } from 'vitest'
import { burndown, type SprintReport } from './burndown'

const work = (issues: number, estimate: string) => ({ issues, estimate, missing: 0 })
const progress = (open: number, finished: number) => ({ open: work(open, `${open}.5`), finished: work(finished, `${finished}`) })
const report = {
  plannedDay: '2027-01-06', atStart: progress(4, 0),
  days: [{ day: '2027-01-04', progress: progress(4, 0) }, { day: '2027-01-05', progress: progress(5, 1) }, { day: '2027-01-06' }, { day: '2027-01-07' }],
} as SprintReport

it('counts issues, with days to come and a guideline to the planned end', () => {
  expect(burndown(report, 'issues')).toEqual({
    open: [4, 4, 5, undefined, undefined], finished: [0, 0, 1, undefined, undefined], guideline: [4, 2.67, 1.33, 0, 0],
  })
})

it('keeps exact estimates', () => {
  expect(burndown(report, 'estimates')).toMatchObject({ open: ['4.5', '4.5', '5.5', undefined, undefined], guideline: ['4.5', 3, 1.5, 0, 0] })
})

it('has no guideline without a planned end', () => {
  expect(burndown({ ...report, plannedDay: undefined }, 'issues').guideline).toBeUndefined()
})
