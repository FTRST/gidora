import { readsQuery, seesFilter } from './filters.ts'
import type { Context, Handlers } from './handlers.ts'
import type { MockBoard, MockIssue, State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { mockSearch, parse } from './jql.ts'
import { can, findProject, requireAccess } from './permissions.ts'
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
export function fitsBoard(state: State, b: MockBoard): (i: MockIssue) => boolean {
  if (!b.jql) return () => true
  try {
    const found = new Set(mockSearch(state, b.jql).map((i) => i.id))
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

export const boardHandlers = {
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
    return view.board(add(state, project!.id, name!, filter!.jql))
  },
  deleteBoard: (c) => {
    const board = boardOf(c)
    requireAccess(c.state, board.projectId)
    if (boardsOf(c.state, board.projectId).length === 1) throw new ApiError(403, 'A project needs at least one board.')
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
    if (jql !== undefined) board.jql = jql
    return own(c.state, board)
  },
} satisfies Partial<Handlers>
