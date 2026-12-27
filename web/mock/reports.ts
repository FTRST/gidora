import type { Schemas } from '../src/api/client'
import { categoryOf, seesIssue, type MockIssue, type MockSprint, type State } from './data.ts'
import { ApiError } from './errors.ts'
import { add, estimateField, estimateOf, plain } from './estimates.ts'
import { follows } from './parents.ts'

type Past = { inside: boolean; finished: boolean; estimate?: number }
const none = { inside: false, finished: false }

/** What an issue was like at a moment: its state now without the later changes. */
function past(state: State, i: MockIssue, sprint: MockSprint, field: string | undefined, moment: string): Past {
  if (i.created > moment) return none
  let status = state.statuses.find((s) => s.id === i.statusId)?.name
  let at = i.sprintId
  let estimate = field ? estimateOf(state, i, field) : undefined
  // A closed sprint had its issues until just after that. The finished ones leave it without a change.
  const left = state.sprints.filter((s) => s.completeDate && s.issues.has(i.id))
    .map((s) => ({ created: new Date(Date.parse(s.completeDate!) + 1).toISOString(), items: [{ field: 'sprint', from: s.name, fromId: String(s.id) }] }))
  for (const { created, items } of [...i.changes, ...left].sort((a, b) => a.created.localeCompare(b.created)).toReversed()) {
    if (created <= moment) break
    for (const item of items) {
      if (item.field === 'status') status = item.from
      if (item.field === 'sprint') at = Number(item.fromId) || undefined
      if (item.field === field) estimate = item.from ? Number(item.from) : undefined
    }
  }
  const id = state.statuses.find((s) => s.name === status)?.id
  return { inside: at === sprint.id, finished: !!id && categoryOf(state, id).key === 'done', estimate }
}

/** Days are those of UTC here, whatever the time zone. */
const dayOf = (moment: string) => moment.slice(0, 10)
const next = (day: string) => new Date(Date.parse(day) + 864e5).toISOString()

export function sprintReport(state: State, sprint: MockSprint, view: (s: MockSprint) => Schemas['Sprint'], timeZone: string): Schemas['SprintReport'] {
  try {
    new Intl.DateTimeFormat('en', { timeZone: timeZone || 'none' })
  } catch {
    throw new ApiError(400, '', { timeZone: 'Send a time zone, such as Europe/Berlin.' })
  }
  const field = estimateField(state, sprint.projectId)
  const out: Schemas['SprintReport'] = {
    sprint: view(sprint), projectKey: state.projects.find((p) => p.id === sprint.projectId)!.key,
    recorded: false, guessed: false, days: [], ...(field && { field }),
  }
  if (sprint.state === 'future') return { ...out, noBurndown: 'notStarted' }
  const until = sprint.completeDate ?? new Date().toISOString()
  const start = sprint.startedAt ?? sprint.startDate!
  if (start > until) return { ...out, noBurndown: 'unknown' }
  out.start = start
  out.recorded = !!sprint.startedAt
  const planned = sprint.endDate && dayOf(sprint.endDate) >= dayOf(start) ? dayOf(sprint.endDate) : undefined
  if (planned) out.plannedDay = planned
  const last = [dayOf(until), planned ?? ''].sort().at(-1)!
  const days: string[] = []
  for (let day = dayOf(start); day <= last && days.length <= 400; day = dayOf(next(day))) days.push(day)
  const long = days.length > 400
  const moments = [start, ...(long ? [until] : days.filter((day) => day <= dayOf(until)).map((day) => next(day) < until ? next(day) : until))]

  const issues = state.issues.filter((i) => i.projectId === sprint.projectId && seesIssue(state, i) && !follows(state, i))
  const states = issues.map((issue) => ({ issue, at: moments.map((m) => past(state, issue, sprint, field?.id, m)) })).filter(({ at }) => at.some((s) => s.inside))
  const work = (found: Past[]): Schemas['SprintWork'] => {
    const known = found.map((s) => s.estimate).filter((n) => n !== undefined)
    return { issues: found.length, ...(field && { estimate: add(known), missing: found.length - known.length }) }
  }
  const progress = (n: number) => {
    const inside = states.map(({ at }) => at[n]!).filter((s) => s.inside)
    return { open: work(inside.filter((s) => !s.finished)), finished: work(inside.filter((s) => s.finished)) }
  }
  if (long) out.noBurndown = 'tooLong'
  else {
    out.atStart = progress(0)
    out.days = days.map((day, n) => ({ day, ...(n + 1 < moments.length && { progress: progress(n + 1) }) }))
  }
  if (sprint.state !== 'closed') return out
  const ends = states.map(({ issue, at }) => {
    const end = at.at(-1)!
    return { issue, seen: at.findLast((s) => s.inside)!, added: !at[0]!.inside, outcome: !end.inside ? 'removed' as const : end.finished ? 'finished' as const : 'unfinished' as const }
  })
  const of = (fits: (e: (typeof ends)[number]) => boolean) => work(ends.filter(fits).map((e) => e.seen))
  out.totals = { finished: of((e) => e.outcome === 'finished'), unfinished: of((e) => e.outcome === 'unfinished'), added: of((e) => e.added), removed: of((e) => e.outcome === 'removed') }
  out.issues = ends.map(({ issue, seen, added, outcome }) => ({
    id: issue.id, key: issue.key, summary: issue.summary, outcome, added, ...(field && seen.estimate !== undefined && { estimate: plain(seen.estimate) }),
  }))
  return out
}
