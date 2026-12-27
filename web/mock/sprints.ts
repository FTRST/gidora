import type { Schemas } from '../src/api/client'
import type { Context, Handlers } from './handlers.ts'
import type { MockBoard, MockIssue, MockSprint, State } from './data.ts'
import { seesIssue, categoryOf } from './data.ts'
import { boardsOf } from './boards.ts'
import { ApiError, notFound } from './errors.ts'
import { sprintReport } from './reports.ts'
import { follows } from './parents.ts'
import { can, findProject, requireAccess } from './permissions.ts'
import { forgetProperties } from './properties.ts'
import type { OperationId } from './contract.ts'

type Request = Pick<Context<OperationId>, 'state' | 'params'>
type Record_ = (state: State, issue: MockIssue, before: MockIssue) => void
export type Place = 'board' | 'backlog' | MockSprint

export const hasSprints = (state: State, project: string) => state.sprints.some((s) => s.projectId === project)
export const activeSprint = (state: State, project: string) => state.sprints.find((s) => s.projectId === project && s.state === 'active')
export const placeOf = (s: MockSprint) => s.position ?? s.id
const done = (state: State, i: MockIssue) => categoryOf(state, i.statusId).key === 'done'

export const boardType = (state: State, board: MockBoard) => hasSprints(state, board.projectId) ? 'scrum' : 'kanban'

/** Whether the page of this place lists the issue. */
export function isIn(state: State, i: MockIssue, place: Place) {
  if (i.archived) return false
  if (typeof place === 'object') return i.projectId === place.projectId && (i.sprintId === place.id || place.issues.has(i.id))
  if (!hasSprints(state, i.projectId)) return i.inBacklog === (place === 'backlog')
  if (place === 'board') return !!i.sprintId && i.sprintId === activeSprint(state, i.projectId)?.id
  return !i.sprintId && !(done(state, i) && (state.withoutFinished.has(i.projectId) || state.sprints.some((s) => s.issues.get(i.id))))
}
/** Whether the board or the backlog page can show the issue. */
export const isListed = (state: State, i: MockIssue) => !i.archived && (!hasSprints(state, i.projectId) || !!i.sprintId || isIn(state, i, 'backlog'))

/** Moves an issue on a board with sprints. */
export function setSprint(state: State, issue: MockIssue, to: MockSprint | undefined, record: Record_) {
  if (issue.sprintId === to?.id) return
  const before = { ...issue }
  issue.sprintId = to?.id
  issue.inBacklog = !to && categoryOf(state, issue.statusId).key === 'new'
  issue.updated = new Date().toISOString()
  record(state, issue, before)
}

export function sprintOf({ state, params }: Request) {
  const s = state.sprints.find((x) => String(x.id) === params.sprintId)
  if (!s || !can(state, 'BROWSE_PROJECTS', s.projectId)) throw notFound('The sprint')
  return s
}

/** The board on which it was created, or the first one if that is gone. */
function originOf(state: State, s: MockSprint) {
  const all = boardsOf(state, s.projectId)
  return (all.find((b) => b.id === s.boardId) ?? all[0]!).id
}

export function presentSprint(state: State, s: MockSprint, origin: string): Schemas['Sprint'] {
  const { id, name, goal, state: phase, startDate, endDate, completeDate } = s
  return {
    id, self: `${origin}/rest/agile/1.0/sprint/${id}`, state: phase, name, goal,
    ...(startDate && { startDate }), ...(endDate && { endDate }), ...(completeDate && { completeDate }),
    originBoardId: originOf(state, s),
  }
}

type Body = Record<string, unknown>
/** Returns the sprint with the changes from body. A full update clears what body leaves out. */
function apply(state: State, sprint: MockSprint, body: Body, full: boolean): MockSprint {
  const out = { ...sprint }
  const errors: Record<string, string> = {}
  const text = (field: string) => {
    const value = body[field] ?? (field in body || full ? '' : undefined)
    if (value === undefined || typeof value === 'string') return value?.trim()
    errors[field] = 'Send text.'
    return undefined
  }
  const name = text('name'), goal = text('goal')
  if (name !== undefined) {
    if (!name || [...name].length > 255 || /[\r\n\0]/.test(name)) errors.name = 'Give the sprint a name of 1 to 255 characters on one line.'
    out.name = name
  }
  if (goal !== undefined) {
    if ([...goal].length > 1000 || goal.includes('\0')) errors.goal = 'Use at most 1,000 characters for the goal, without zero bytes.'
    out.goal = goal
  }
  if (sprint.state !== 'closed') {
    for (const field of ['startDate', 'endDate'] as const) {
      const value = text(field)
      if (value === undefined) continue
      const valid = !value || /^\d{4}-\d\d-\d\dT.*(Z|[+-]\d\d:?\d\d)$/.test(value) && Number.isFinite(Date.parse(value))
      if (!valid) errors[field] = 'Use a time such as 2027-01-31T09:00:00.000Z.'
      out[field] = value && valid ? new Date(value).toISOString() : undefined
    }
    if (body.originBoardId != null && body.originBoardId !== originOf(state, sprint)) errors.originBoardId = 'A sprint stays on its board.'
  }
  if (!Object.keys(errors).length && out.startDate && out.endDate && out.endDate <= out.startDate) errors.endDate = 'The sprint must end after it starts.'
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
  return out
}

const issuesOf = (state: State, sprint: MockSprint) => state.issues.filter((i) => i.sprintId === sprint.id && !follows(state, i))
function counts(state: State, sprint: MockSprint) {
  if (sprint.state === 'closed') {
    const had = state.issues.filter((i) => sprint.issues.has(i.id) && seesIssue(state, i))
    const finished = had.filter((i) => sprint.issues.get(i.id)).length
    return { finished, unfinished: had.length - finished }
  }
  const all = issuesOf(state, sprint).filter(i => seesIssue(state, i))
  const finished = all.filter((i) => done(state, i)).length
  return { finished, unfinished: all.length - finished }
}

export function sprintHandlers(record: Record_) {
  function close(state: State, sprint: MockSprint, to?: MockSprint) {
    for (const i of issuesOf(state, sprint)) {
      const finished = done(state, i)
      sprint.issues.set(i.id, finished)
      if (finished) i.sprintId = undefined
      else setSprint(state, i, to, record)
    }
    Object.assign(sprint, { state: 'closed', completeDate: new Date().toISOString() })
  }
  function update(c: Request & { body: unknown }, full: boolean) {
    const { state } = c
    const sprint = sprintOf(c)
    requireAccess(state, sprint.projectId, 'MANAGE_SPRINTS_PERMISSION')
    const body = c.body as Body
    const next = apply(state, sprint, body, full)
    const wanted = body.state ?? sprint.state
    const starts = sprint.state === 'future' && wanted === 'active', ends = sprint.state === 'active' && wanted === 'closed'
    if (!starts && !ends && wanted !== sprint.state) throw new ApiError(400, '', { state: 'A future sprint can become active, and an active one closed. Nothing else is possible.' })
    if (wanted === 'active' && !(next.startDate && next.endDate)) throw new ApiError(400, '', { endDate: 'An active sprint needs a start and an end.' })
    if (starts && activeSprint(state, sprint.projectId)) throw new ApiError(400, 'This board already has an active sprint. Complete it first.')
    Object.assign(sprint, next)
    if (starts) Object.assign(sprint, { state: 'active', startedAt: new Date().toISOString() })
    if (ends) close(state, sprint)
    return sprint
  }
  const handlers = {
    getAllSprints: (c) => {
      const board = c.state.boards.find((b) => String(b.id) === c.params.boardId)
      if (!board || !can(c.state, 'BROWSE_PROJECTS', board.projectId)) throw notFound('The board')
      const order = ['closed', 'active', 'future']
      const states = c.query.getAll('state').flatMap((v) => v.split(',')).filter(Boolean)
      if (states.some((s) => !order.includes(s))) throw new ApiError(400, 'state must be future, active or closed.')
      const all = c.state.sprints.filter((s) => s.projectId === board.projectId && (!states.length || states.includes(s.state)))
        .sort((a, b) => order.indexOf(a.state) - order.indexOf(b.state) || placeOf(a) - placeOf(b))
      const startAt = Number(c.query.get('startAt') ?? 0), maxResults = Math.min(100, Number(c.query.get('maxResults') ?? 50))
      const values = all.slice(startAt, startAt + maxResults)
      return { startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length, values: values.map(c.view.sprint) }
    },
    createSprint: ({ state, view, body }) => {
      const input = body as Body
      const board = state.boards.find((b) => b.id === input.originBoardId)
      if (!input.originBoardId) throw new ApiError(400, '', { originBoardId: 'Choose a board.' })
      if (!board || !can(state, 'BROWSE_PROJECTS', board.projectId)) throw notFound('The board')
      requireAccess(state, board.projectId, 'MANAGE_SPRINTS_PERMISSION')
      const sprint = apply(state, { id: 0, projectId: board.projectId, boardId: board.id, state: 'future', name: '', goal: '', issues: new Map() }, input, true)
      sprint.id = state.nextId++
      state.sprints.push(sprint)
      return view.sprint(sprint)
    },
    getSprint: (c) => c.view.sprint(sprintOf(c)),
    updateSprint: (c) => c.view.sprint(update(c, true)),
    partiallyUpdateSprint: (c) => c.view.sprint(update(c, false)),
    deleteSprint: (c) => {
      const sprint = sprintOf(c)
      requireAccess(c.state, sprint.projectId, 'MANAGE_SPRINTS_PERMISSION')
      if (sprint.state === 'closed') requireAccess(c.state, sprint.projectId, 'ADMINISTER_PROJECTS')
      for (const i of issuesOf(c.state, sprint)) setSprint(c.state, i, undefined, record)
      forgetProperties(c.state, `sprint:${sprint.id}`)
      c.state.sprints = c.state.sprints.filter((s) => s !== sprint)
      return undefined
    },
    swapSprint: (c) => {
      const { state } = c
      const sprint = sprintOf(c)
      const id = (c.body as Body).sprintToSwapWith
      if (!Number.isInteger(id)) throw new ApiError(400, '', { sprintToSwapWith: 'Choose a sprint.' })
      requireAccess(state, sprint.projectId, 'MANAGE_SPRINTS_PERMISSION')
      const other = sprintOf({ state, params: { sprintId: String(id) } })
      if (other.projectId !== sprint.projectId || sprint.state !== 'future' || other.state !== 'future') {
        throw new ApiError(400, '', { sprintToSwapWith: 'Only future sprints of the same board can swap places.' })
      }
      ;[sprint.position, other.position] = [placeOf(other), placeOf(sprint)]
      return undefined
    },
    getClosedSprints: (c) => {
      const { id } = findProject(c.state, c.params.projectIdOrKey)
      const all = c.state.sprints.filter((s) => s.projectId === id && s.state === 'closed')
        .sort((a, b) => b.completeDate!.localeCompare(a.completeDate!) || b.id - a.id)
      const startAt = Number(c.query.get('startAt') ?? 0), maxResults = Math.min(100, Number(c.query.get('maxResults') ?? 20))
      const values = all.slice(startAt, startAt + maxResults).map((s) => ({ sprint: c.view.sprint(s), counts: counts(c.state, s) }))
      return { startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length, values }
    },
    getBacklogSettings: ({ state, params }) => ({ withoutFinished: state.withoutFinished.has(findProject(state, params.projectIdOrKey).id) }),
    setBacklogSettings: ({ state, params, body }) => {
      if (typeof body?.withoutFinished !== 'boolean') throw new ApiError(400, '', { withoutFinished: 'Send true or false.' })
      const { id } = findProject(state, params.projectIdOrKey)
      requireAccess(state, id, 'MANAGE_SPRINTS_PERMISSION')
      if (body.withoutFinished) state.withoutFinished.add(id)
      else state.withoutFinished.delete(id)
      return undefined
    },
    getSprintCounts: (c) => counts(c.state, sprintOf(c)),
    getSprintReport: (c) => sprintReport(c.state, sprintOf(c), c.view.sprint, c.query.get('timeZone') ?? ''),
    completeSprint: (c) => {
      const { state, body } = c
      const sprint = sprintOf(c)
      requireAccess(state, sprint.projectId, 'MANAGE_SPRINTS_PERMISSION')
      if (sprint.state !== 'active') throw new ApiError(409, 'This sprint isn’t active any more.')
      const to = state.sprints.find((s) => s.id === body.moveTo && s.projectId === sprint.projectId && s.state === 'future')
      if (body.moveTo != null && !to) throw new ApiError(400, '', { moveTo: 'Choose a future sprint of this board.' })
      const now = counts(state, sprint)
      if (now.finished !== body.finished || now.unfinished !== body.unfinished) {
        throw new ApiError(409, 'The issues in this sprint have changed. Check the numbers and try again.')
      }
      close(state, sprint, to)
      return undefined
    },
  } satisfies Partial<Handlers>
  return handlers
}
