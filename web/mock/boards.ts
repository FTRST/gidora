import { readsQuery, seesFilter } from './filters.ts'
import type { Context, Handlers } from './handlers.ts'
import type { MockBoard, MockIssue, State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { mockSearch, parse } from './jql.ts'
import { can, findProject, requireAccess } from './permissions.ts'
import { forgetProperties } from './properties.ts'
import type { OperationId } from './contract.ts'

type Asked = Pick<Context<OperationId>, 'state' | 'params' | 'query'>

/** The boards of a project, the first one first. */
export const boardsOf = (state: State, project: string) => state.boards.filter((b) => b.projectId === project).sort((a, b) => a.id - b.id)

/** Its own name, or that of its project. */
export const boardName = (state: State, b: MockBoard) => b.name ?? state.projects.find((p) => p.id === b.projectId)!.name

export function boardOf({ state, params }: Pick<Asked, 'state' | 'params'>) {
  const b = state.boards.find((x) => String(x.id) === params.boardId)
  if (!b || !can(state, 'BROWSE_PROJECTS', b.projectId)) throw notFound('The board')
  return b
}

/** The board of the project that boardId names, or the first one. */
export function boardIn({ state, params, query }: Asked) {
  const all = boardsOf(state, findProject(state, params.projectIdOrKey).id)
  const b = query.has('boardId') ? all.find((x) => String(x.id) === query.get('boardId')) : all[0]
  if (!b) throw notFound('The board')
  return b
}

/** What the filter of a board finds for this person. */
export function fitsBoard(state: State, b: Pick<MockBoard, 'jql'>, extra: string[] = []): (i: MockIssue) => boolean {
  if (!b.jql && !extra.length) return () => true
  try {
    const found = new Set(mockSearch(state, b.jql, extra).map((i) => i.id))
    return (i) => found.has(i.id)
  } catch (error) {
    if (!(error instanceof ApiError)) throw error
    throw new ApiError(400, '', { filter: 'The filter of this board names something that was deleted or that you can’t see.' })
  }
}

function problem(state: State, jql: string) {
  try {
    const tree = parse(jql, state)
    if (tree.orderBy) return 'Leave out ORDER BY.'
    return /\bmembersOf\s*\(/i.test(jql) ? 'Leave out membersOf().' : ''
  } catch (error) {
    if (!(error instanceof ApiError)) throw error
    return error.message
  }
}

/** Checks what is there and returns it as it is stored. */
function check(state: State, body: { name?: string; jql?: string }) {
  const errors: Record<string, string> = {}
  const name = body.name?.trim(), jql = body.jql?.trim()
  if (name !== undefined && (!name || [...name].length > 254 || /[\r\n\0]/.test(name))) errors.name = 'Give the board a name of 1 to 254 characters on one line.'
  const wrong = jql && problem(state, jql)
  if (wrong) errors.jql = wrong
  return { name, jql, errors }
}

function add(state: State, projectId: string, name: string, jql: string) {
  if (boardsOf(state, projectId).length >= 50) throw new ApiError(400, '', { board: 'A project can have at most 50 boards.' })
  const board: MockBoard = { id: state.nextId++, name, projectId, jql }
  state.boards.push(board)
  return board
}

const own = (state: State, b: MockBoard) => ({ id: b.id, name: boardName(state, b), jql: b.jql })

export function fromFilter(state: State, board: MockBoard, id: string) {
  return board.source === id && state.filters.some((f) => f.id === id && seesFilter(state, f))
}

export function readableQuick(c: Asked) {
  return (boardOf(c).quick ?? []).map((f) => ({ ...f, jql: problem(c.state, f.jql) ? undefined : f.jql }))
}

function changeQuick(c: Context<'createQuickFilter' | 'updateQuickFilter' | 'deleteQuickFilter'>, remove = false) {
  const board = boardOf(c)
  requireAccess(c.state, board.projectId)
  const all = board.quick ??= []
  const old = all.find((f) => String(f.id) === c.params.quickFilterId)
  if (c.params.quickFilterId && !old) throw notFound('The quick filter')
  if (!old && all.length >= 20) throw new ApiError(400, '', { board: 'A board can have at most 20 quick filters.' })
  const body = remove ? undefined : c.body
  if (old && (remove || body?.position !== undefined)) {
    if (body && (Object.keys(body).length !== 1 || !Number.isInteger(body.position) || body.position! < 0 || body.position! >= all.length)) throw new ApiError(400, '', { position: 'Choose a position.' })
    all.splice(all.indexOf(old), 1)
    if (body) all.splice(body.position!, 0, old)
    all.forEach((f, i) => { f.position = i })
    return { ...old, jql: undefined }
  }
  const { name, jql, errors } = check(c.state, { name: body?.name ?? '', jql: body?.jql })
  const description = body?.description?.trim() ?? old?.description ?? ''
  if (body?.position !== undefined) errors.position = 'Add at the end.'
  if (!jql || jql.includes('\0')) errors.jql = 'Enter a query.'
  if (description.includes('\0') || [...description].length > 1000) errors.description = 'Use at most 1,000 characters.'
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
  const filter = { boardId: board.id, name: name!, jql: jql!, description, position: old?.position ?? all.length, id: old?.id ?? c.state.nextId++ }
  all[filter.position] = filter
  return filter
}

export const boardHandlers = {
  createQuickFilter: changeQuick,
  updateQuickFilter: changeQuick,
  deleteQuickFilter: (c) => { changeQuick(c, true) },
  getQuickFilter: (c) => {
    const filter = readableQuick(c).find((f) => String(f.id) === c.params.quickFilterId)
    if (!filter) throw notFound('The quick filter')
    return filter
  },
  toggleFeatures: (c) => {
    boardOf(c)
    throw new ApiError(400, '', { feature: 'Board features have no independent switches.' })
  },
  createBoard: ({ state, view, body }) => {
    const { name, errors } = check(state, { name: body.name ?? '' })
    const { type, projectKeyOrId } = body.location ?? {}
    if (body.type !== 'kanban' && body.type !== 'scrum') errors.type = 'Use kanban or scrum.'
    const filter = state.filters.find((f) => f.id === String(body.filterId) && seesFilter(state, f) && readsQuery(state, f))
    if (!filter) errors.filterId = 'Choose a filter whose query you can see.'
    const project = state.projects.find((p) => [p.id, p.key, ...p.formerKeys ?? []].includes(projectKeyOrId?.toUpperCase() ?? ''))
    if (type !== 'project' || !project || !can(state, 'BROWSE_PROJECTS', project.id)) errors.location = 'Choose a project.'
    if (Object.keys(errors).length) throw new ApiError(400, '', errors)
    requireAccess(state, project!.id)
    const wrong = filter!.jql && problem(state, filter!.jql)
    if (wrong) throw new ApiError(400, '', { filterId: wrong })
    const board = add(state, project!.id, name!, filter!.jql)
    board.source = filter!.id
    return view.board(board)
  },
  deleteBoard: (c) => {
    const board = boardOf(c)
    requireAccess(c.state, board.projectId)
    if (boardsOf(c.state, board.projectId).length === 1) throw new ApiError(403, 'A project needs at least one board.')
    forgetProperties(c.state, `board:${board.id}`)
    c.state.boards = c.state.boards.filter((b) => b !== board)
    return undefined
  },
  getProjectBoards: ({ state, params }) => {
    const { id } = findProject(state, params.projectIdOrKey)
    requireAccess(state, id)
    return { values: boardsOf(state, id).map((b) => own(state, b)) }
  },
  createProjectBoard: ({ state, params, body }) => {
    const { id } = findProject(state, params.projectIdOrKey)
    requireAccess(state, id)
    const { name, jql, errors } = check(state, { name: body.name ?? '', jql: body.jql })
    if (Object.keys(errors).length) throw new ApiError(400, '', errors)
    return own(state, add(state, id, name!, jql ?? ''))
  },
  updateBoard: (c) => {
    const board = boardOf(c)
    requireAccess(c.state, board.projectId)
    const { name, jql, errors } = check(c.state, c.body)
    if (Object.keys(errors).length) throw new ApiError(400, '', errors)
    if (name !== undefined) board.name = name
    if (jql !== undefined && board.jql !== jql) {
      delete board.source
      board.jql = jql
    }
    return own(c.state, board)
  },
} satisfies Partial<Handlers>
