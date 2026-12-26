import { api, type Schemas } from '../api/client'

export type Sprint = Schemas['Sprint']
/** What people can do with a sprint, with the messages for the button and the result. */
export const sprintActions = {
  create: { label: 'sprint.create', done: 'sprint.createDone' },
  edit: { label: 'sprint.edit', done: 'sprint.editDone' },
  start: { label: 'sprint.start', done: 'sprint.startDone' },
  complete: { label: 'sprint.complete', done: 'sprint.completeDone' },
  delete: { label: 'sprint.delete', done: 'sprint.deleteDone' },
}
export type SprintAction = keyof typeof sprintActions

const two = (n: number) => String(n).padStart(2, '0')
/** The day of a moment, where the reader is, as a date input wants it. */
export function toDay(moment: string | Date | undefined) {
  if (!moment) return ''
  const d = new Date(moment)
  return `${String(d.getFullYear()).padStart(4, '0')}-${two(d.getMonth() + 1)}-${two(d.getDate())}`
}
/** A sprint starts when its first day does and ends when its last day does. */
export const startOf = (day: string) => new Date(`${day}T00:00:00`).toISOString()
export const endOf = (day: string) => new Date(`${day}T23:59:59`).toISOString()

/** The planned end if that is still to come, or else two weeks from now. */
export function suggestedEnd(planned: string | undefined, now = new Date()) {
  if (planned && new Date(planned) > now) return toDay(planned)
  const end = new Date(now)
  end.setDate(end.getDate() + 14)
  return toDay(end)
}

/** The active and future sprints. */
export async function openSprints(boardId: number, signal: AbortSignal) {
  const all: Sprint[] = []
  for (;;) {
    const startAt = all.length
    const { data } = await api.GET('/rest/agile/1.0/board/{boardId}/sprint', {
      signal, params: { path: { boardId } }, querySerializer: () => `state=active,future&maxResults=100&startAt=${startAt}`,
    })
    const page = data as { values: Sprint[]; isLast: boolean } | undefined
    if (!page?.values) throw new Error()
    all.push(...page.values)
    if (page.isLast || !page.values.length) return all
  }
}
