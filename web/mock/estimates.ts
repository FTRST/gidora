import type { MockIssue, State } from './data.ts'
import { seesIssue } from './data.ts'
import { contextFor, existsFor } from './contexts.ts'
import { ApiError, notFound } from './errors.ts'
import { activeFields } from './fields.ts'
import type { Handlers } from './handlers.ts'
import { follows } from './parents.ts'
import { can, findProject, requireAccess } from './permissions.ts'
import { isIn } from './sprints.ts'

const numbers = (state: State, project: string) => activeFields(state).filter((f) => f.kind === 'float' && contextFor(f, project)).map(({ id, name }) => ({ id, name }))
export const estimateOf = (state: State, issue: MockIssue, field: string) =>
  existsFor(state.fields.find((f) => f.id === field)!, issue) ? issue.custom?.[field]?.[0] as number | undefined : undefined
export const estimateField = (state: State, project: string) => numbers(state, project).find((f) => f.id === state.estimates.get(project))

// Without an exponent, like the server.
export const plain = (n: number) => /e/.test(String(n)) ? n.toLocaleString('en', { useGrouping: false, maximumSignificantDigits: 15 }) : String(n)
/** Adds decimals exactly, for numbers of an ordinary size. */
export function add(values: number[]) {
  const places = Math.max(0, ...values.map((n) => plain(n).split('.')[1]?.length ?? 0))
  return plain(Number(values.reduce((a, b) => a + b, 0).toFixed(places)))
}

/** The sums of the estimates of a project. `keyOf` names the list that an issue is in, if any. */
export function estimates(state: State, project: string, keyOf: (issue: MockIssue) => string | undefined) {
  const field = estimateField(state, project)
  if (!field) return
  const lists: Record<string, (number | undefined)[]> = {}
  for (const issue of state.issues) {
    const key = issue.projectId === project && seesIssue(state, issue) && !follows(state, issue) ? keyOf(issue) : undefined
    if (key !== undefined) (lists[key] ??= []).push(estimateOf(state, issue, field.id))
  }
  const sums = Object.fromEntries(Object.entries(lists).map(([key, all]) => {
    const known = all.filter((n) => n !== undefined)
    return [key, { sum: add(known), missing: all.length - known.length }]
  }))
  return { field, sums }
}

type Asked = { state: State; params: Record<string, string>; query: URLSearchParams }
export function estimateHandlers(issueOf: (c: Asked) => MockIssue, edit: (state: State, issue: MockIssue, fields: Record<string, unknown>) => void) {
  function chosen(c: Asked) {
    const { state, query } = c
    const id = query.get('boardId') ?? ''
    if (!/^\d+$/.test(id)) throw new ApiError(400, 'boardId must be the ID of a board.')
    const board = state.boards.find((b) => String(b.id) === id)
    if (!board || !can(state, 'BROWSE_PROJECTS', board.projectId)) throw notFound('The board')
    const field = estimateField(state, board.projectId)
    if (!field) throw new ApiError(400, 'This board has no field for estimates.')
    const issue = issueOf(c)
    if (issue.projectId !== board.projectId) throw notFound('The issue')
    return { field, issue }
  }
  function answer(c: Asked) {
    const { field, issue } = chosen(c)
    const value = estimateOf(c.state, issue, field.id)
    return { fieldId: field.id, value: value === undefined ? null : plain(value) }
  }
  return {
    getIssueEstimationForBoard: answer,
    estimateIssueForBoard: (c) => {
      const { field, issue } = chosen(c)
      const value = c.body?.value
      if (value !== null && typeof value !== 'string') throw new ApiError(400, '', { value: 'Send a number as text.' })
      const text = value?.trim() ?? ''
      if (text && !/^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?$/.test(text)) throw new ApiError(400, '', { value: 'Enter a number.' })
      requireAccess(c.state, issue.projectId, 'EDIT_ISSUES', issue)
      edit(c.state, issue, { [field.id]: text ? Number(text) : null })
      return answer(c)
    },
    getEstimation: ({ state, params }) => {
      const { id } = findProject(state, params.projectIdOrKey)
      return { fieldId: estimateField(state, id)?.id ?? null, fields: numbers(state, id) }
    },
    setEstimation: ({ state, params, body }) => {
      const { id } = findProject(state, params.projectIdOrKey)
      requireAccess(state, id, 'ADMINISTER_PROJECTS')
      const { fieldId } = body
      if (fieldId === null) state.estimates.delete(id)
      else if (numbers(state, id).some((f) => f.id === fieldId)) state.estimates.set(id, fieldId)
      else throw new ApiError(400, '', { fieldId: 'Choose a number field, or null for no estimates.' })
      return undefined
    },
    getBacklogEstimates: ({ state, params }) => {
      const found = estimates(state, findProject(state, params.projectIdOrKey).id, (i) => i.sprintId ? String(i.sprintId) : isIn(state, i, 'backlog') ? '0' : undefined)
      return found ? { estimates: found } : {}
    },
  } satisfies Partial<Handlers>
}
