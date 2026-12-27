import type { Schemas } from '../api/client'

export type SprintReport = Schemas['SprintReport']
export type Work = Schemas['SprintWork']
export type Count = 'estimates' | 'issues'

export const amount = (work: Work, by: Count) => by === 'estimates' ? work.estimate ?? '0' : work.issues

/** The lines of a burndown, from the start of the sprint to the end of each day. */
export function burndown({ atStart, days, plannedDay }: SprintReport, by: Count) {
  const points = [atStart, ...days.map((d) => d.progress)]
  const first = atStart ? amount(atStart.open, by) : 0
  // The guideline reaches zero with the day of the planned end and stays there.
  const planned = days.findIndex((d) => d.day === plannedDay) + 1
  const guideline = (n: number) => n >= planned ? 0 : Number((Number(first) * (1 - n / planned)).toPrecision(3))
  return {
    open: points.map((p) => p && amount(p.open, by)),
    finished: points.map((p) => p && amount(p.finished, by)),
    guideline: planned ? points.map((_, n) => n ? guideline(n) : first) : undefined,
  }
}

export const emptySprint = ({ atStart, days }: SprintReport) =>
  ![atStart, ...days.map((d) => d.progress)].some((p) => p && p.open.issues + p.finished.issues)
