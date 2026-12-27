import type { Schemas } from '../src/api/client'
import { categoryOf, seesIssue, type MockIssue, type MockSprint, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { add, estimateField, estimateOf, plain } from './estimates.ts'
import { readsQuery, seesFilter } from './filters.ts'
import type { Handlers } from './handlers.ts'
import { mockSearch } from './jql.ts'
import { follows } from './parents.ts'
import { findProject } from './permissions.ts'

type Past = { inside: boolean; finished: boolean; estimate?: number }

/** What an issue was like at a moment: its state now without the later changes. */
function before(state: State, i: MockIssue, field: string | undefined, moment: string) {
  if (i.created > moment) return
  let status = state.statuses.find((s) => s.id === i.statusId)?.name
  let at = i.sprintId
  let estimate = field ? estimateOf(state, i, field) : undefined
  // A closed sprint had its issues until just after that. The finished ones leave it without a change.
  if (i.archived && i.archived.date <= moment) return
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
  return { id, status: status ?? '', category: id ? categoryOf(state, id).key : 'unknown', sprint: at, estimate }
}
function past(state: State, i: MockIssue, sprint: MockSprint, field: string | undefined, moment: string): Past {
  const was = before(state, i, field, moment)
  return { inside: was?.sprint === sprint.id, finished: was?.category === 'done', estimate: was?.estimate }
}
const work = (found: Past[], estimated: boolean): Schemas['SprintWork'] => {
  const known = found.map((s) => s.estimate).filter((n) => n !== undefined)
  return { issues: found.length, ...(estimated && { estimate: add(known), missing: found.length - known.length }) }
}

/** Days are those of UTC here, whatever the time zone. */
const dayOf = (moment: string) => moment.slice(0, 10)
const next = (day: string) => new Date(Date.parse(day) + 864e5).toISOString()

function checkZone(timeZone: string) {
  try {
    new Intl.DateTimeFormat('en', { timeZone: timeZone || 'none' })
  } catch {
    throw new ApiError(400, '', { timeZone: 'Send a time zone, such as Europe/Berlin.' })
  }
}

export function sprintReport(state: State, sprint: MockSprint, view: (s: MockSprint) => Schemas['Sprint'], timeZone: string): Schemas['SprintReport'] {
  checkZone(timeZone)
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
  const progress = (n: number) => {
    const inside = states.map(({ at }) => at[n]!).filter((s) => s.inside)
    return { open: work(inside.filter((s) => !s.finished), !!field), finished: work(inside.filter((s) => s.finished), !!field) }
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
  const of = (fits: (e: (typeof ends)[number]) => boolean) => work(ends.filter(fits).map((e) => e.seen), !!field)
  out.totals = { finished: of((e) => e.outcome === 'finished'), unfinished: of((e) => e.outcome === 'unfinished'), added: of((e) => e.added), removed: of((e) => e.outcome === 'removed') }
  out.issues = ends.map(({ issue, seen, added, outcome }) => ({
    id: issue.id, key: issue.key, summary: issue.summary, outcome, added, ...(field && seen.estimate !== undefined && { estimate: plain(seen.estimate) }),
  }))
  return out
}

/** The names of the days, and the start of the first one with the ends of all. */
function period(query: URLSearchParams) {
  const from = query.get('from') ?? '', to = query.get('to') ?? ''
  const isDay = (text: string) => /^\d{4}-\d\d-\d\d$/.test(text) && Number.isFinite(Date.parse(text))
  for (const [name, day] of [['from', from], ['to', to]] as const) if (!isDay(day)) throw new ApiError(400, '', { [name]: 'Send a day, such as 2027-01-31.' })
  checkZone(query.get('timeZone') ?? '')
  if (to < from) throw new ApiError(400, '', { to: 'The last day must not be before the first.' })
  if (Date.parse(to) - Date.parse(from) >= 400 * 864e5) throw new ApiError(400, '', { to: 'Choose at most 400 days.' })
  const now = new Date().toISOString()
  const days: string[] = []
  for (let day = from; day <= to && day <= dayOf(now); day = dayOf(next(day))) days.push(day)
  return { days, moments: [new Date(from).toISOString(), ...days.map((day) => next(day) < now ? next(day) : now)] }
}

export const reportHandlers = {
  getVelocity: ({ state, params, view }) => {
    const { id } = findProject(state, params.projectIdOrKey)
    const field = estimateField(state, id)
    const issues = state.issues.filter((i) => i.projectId === id && seesIssue(state, i) && !follows(state, i))
    const sprints = state.sprints.filter((s) => s.projectId === id && s.state === 'closed')
      .sort((a, b) => b.completeDate!.localeCompare(a.completeDate!) || b.id - a.id).slice(0, 10).reverse()
    return {
      guessed: false, ...(field && { field }),
      sprints: sprints.map((sprint) => {
        const at = (moment: string) => issues.map((i) => past(state, i, sprint, field?.id, moment)).filter((s) => s.inside)
        const start = sprint.startedAt ?? sprint.startDate
        return {
          sprint: view.sprint(sprint), ...(start && start < sprint.completeDate! && { planned: work(at(start), !!field) }),
          finished: work(at(sprint.completeDate!).filter((s) => s.finished), !!field),
        }
      }),
    }
  },
  getStatusHistory: ({ state, params, query }) => {
    const { id } = findProject(state, params.projectIdOrKey)
    const { days, moments } = period(query)
    const zeros = () => days.map(() => 0)
    const categories = new Map<Schemas['CategoryCounts']['category'], number[]>([['new', zeros()], ['indeterminate', zeros()], ['done', zeros()]])
    const statuses = new Map<string, Schemas['StatusCounts']>()
    for (const issue of state.issues.filter((i) => i.projectId === id && seesIssue(state, i))) {
      moments.slice(1).forEach((moment, n) => {
        const was = before(state, issue, undefined, moment)
        if (!was) return
        const category = was.category as Schemas['CategoryCounts']['category']
        if (!categories.has(category)) categories.set(category, zeros())
        categories.get(category)![n]!++
        if (!statuses.has(was.status)) statuses.set(was.status, { ...(was.id && { id: was.id }), name: was.status, counts: zeros() })
        statuses.get(was.status)!.counts[n]!++
      })
    }
    const place = (s: Schemas['StatusCounts']) => state.statuses.findIndex((x) => x.id === s.id) + 1 || Infinity
    return {
      days, guessed: false, categories: [...categories].map(([category, counts]) => ({ category, counts })),
      statuses: [...statuses.values()].sort((a, b) => place(a) === place(b) ? a.name.localeCompare(b.name) : place(a) - place(b)),
    }
  },
  getFilterProgress: ({ state, params, query }) => {
    const filter = state.filters.find((f) => f.id === params.id)
    if (!filter || !seesFilter(state, filter)) throw notFound('The filter')
    const { days, moments } = period(query)
    const broken = new ApiError(400, '', { filter: 'The filter names something that was deleted or that you can’t see.' })
    if (!readsQuery(state, filter)) throw broken
    let found: MockIssue[]
    try {
      found = mockSearch(state, filter.jql)
    } catch (error) {
      throw error instanceof ApiError ? broken : error
    }
    const states = found.map((i) => moments.map((moment) => before(state, i, undefined, moment)))
    return {
      name: filter.name, guessed: false,
      days: days.map((day, n) => ({
        day, created: states.filter((at) => at[n + 1] && !at[n]).length,
        finished: states.filter((at) => at[n + 1]?.category === 'done' && at[n]?.category !== 'done').length,
      })),
    }
  },
} satisfies Partial<Handlers>
