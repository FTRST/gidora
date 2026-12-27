import { ref, shallowRef, watch, type WatchSource } from 'vue'
import { api, type Schemas } from '../api/client'
import { amount, type Count, type Work } from './burndown'
import { toDay } from './sprints'

export type Velocity = Schemas['Velocity']
export type StatusHistory = Schemas['StatusHistory']
export type FilterProgress = Schemas['FilterProgress']
export type Per = 'week' | 'day'

/** How many days back a report can go. */
export const lengths = [30, 90, 365]

/** Some browsers don't know the zone, or name one that no list has. */
export function timeZone() {
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
  return !zone || zone === 'Etc/Unknown' ? 'UTC' : zone
}

const move = (day: string, by: number) => new Date(Date.parse(day) + by * 864e5).toISOString().slice(0, 10)
/** The Monday of the week that has this day. */
const monday = (day: string) => move(day, -((new Date(day).getUTCDay() + 6) % 7))

/** The last days until today, from a Monday on if they are counted by week. */
export function period(days: number, per: Per = 'day', now = new Date()) {
  const to = toDay(now)
  const from = move(to, 1 - days)
  return { from: per === 'week' ? monday(from) : from, to, timeZone: timeZone() }
}

/** Adds up the days of each week, under its Monday. */
export function weeks(days: FilterProgress['days']) {
  const out: FilterProgress['days'] = []
  for (const { day, created, finished } of days) {
    const start = monday(day)
    if (out.at(-1)?.day !== start) out.push({ day: start, created: 0, finished: 0 })
    out.at(-1)!.created += created
    out.at(-1)!.finished += finished
  }
  return out
}

/** The amount of work, or undefined if nobody knows. */
export const known = (work: Work | undefined, by: Count) => work && amount(work, by)

/** Imported statuses can lack an ID, and two statuses can have the same name. */
export const statusKey = ({ id, name }: Schemas['StatusCounts']) => id ?? `name:${name}`

export const velocity = (projectIdOrKey: string, signal: AbortSignal) =>
  api.GET('/rest/gidora/1/project/{projectIdOrKey}/velocity', { signal, params: { path: { projectIdOrKey } } })

export const history = (projectIdOrKey: string, days: number, signal: AbortSignal) =>
  api.GET('/rest/gidora/1/project/{projectIdOrKey}/status-history', { signal, params: { path: { projectIdOrKey }, query: period(days) } })

export const filterProgress = (id: number, days: number, per: Per, signal: AbortSignal) =>
  api.GET('/rest/gidora/1/filter/{id}/progress', { signal, params: { path: { id }, query: period(days, per) } })

export const sprintReport = (sprintId: number, signal: AbortSignal) =>
  api.GET('/rest/gidora/1/sprint/{sprintId}/report', { signal, params: { path: { sprintId }, query: { timeZone: timeZone() } } })

type Answer<T> = { data?: T; error?: unknown; response: Response }
/** Reads a report, again whenever one of the sources changes. The old one stays until
 * then, for the choices beside it. Don't show its numbers unless `status` is `ready`. */
export function useReport<T>(sources: WatchSource[], read: (signal: AbortSignal) => Promise<Answer<T>>, supplied: () => T | undefined) {
  const report = shallowRef<T>()
  const status = ref<'loading' | 'ready' | 'missing' | 'refused' | 'slow' | 'failed'>('loading')
  const retry = ref(0)
  watch([supplied, ...sources, retry], async (_, __, cleanup) => {
    const data = supplied()
    if (data) {
      report.value = data
      status.value = 'ready'
      return
    }
    const controller = new AbortController()
    cleanup(() => controller.abort())
    status.value = 'loading'
    let answer: Answer<T> | undefined
    try {
      answer = await read(controller.signal)
    } catch {
      // Handled below, like an answer without data.
    }
    if (controller.signal.aborted) return
    report.value = answer?.data
    const code = answer?.response.status
    status.value = answer?.data ? 'ready' : code === 404 ? 'missing' : code === 400 ? 'refused' : code === 503 ? 'slow' : 'failed'
  }, { immediate: true })
  return { report, status, retry }
}
