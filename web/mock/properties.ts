// Properties that programs keep next to things in the tracker. They live in one
// map per thing, keyed by kind and ID.
import type { components } from '../src/api/schema'
import type { Context, Handlers } from './handlers.ts'
import type { MockBoard, MockIssue, MockProject, MockSprint, State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { can, findProject } from './permissions.ts'
import { seesComment, seesIssue, visibleTypes, visibleUsers } from './data.ts'

type S = components['schemas']
type Kind = 'issue' | 'comment' | 'project' | 'user' | 'issuetype' | 'board' | 'sprint'
type Operations = 'getIssuePropertyKeys' | 'deleteIssueProperty' | 'getIssueProperty' | 'setIssueProperty'
  | 'getCommentPropertyKeys' | 'deleteCommentProperty' | 'getCommentProperty' | 'setCommentProperty'
  | 'getProjectPropertyKeys' | 'deleteProjectProperty' | 'getProjectProperty' | 'setProjectProperty'
  | 'getUserPropertyKeys' | 'deleteUserProperty' | 'getUserProperty' | 'setUserProperty'
  | 'getIssueTypePropertyKeys' | 'deleteIssueTypeProperty' | 'getIssueTypeProperty' | 'setIssueTypeProperty'
  | 'getBoardPropertyKeys' | 'deleteBoardProperty' | 'getBoardProperty' | 'setBoardProperty'
  | 'getPropertiesKeys' | 'deleteProperty' | 'getProperty' | 'setProperty'
  | 'bulkSetIssuesPropertiesList' | 'bulkSetIssuePropertiesByIssue' | 'bulkDeleteIssueProperty' | 'bulkSetIssueProperty'
type Asked = Pick<Context<Operations>, 'state' | 'params' | 'query'>

const name = (kind: Kind, id: string) => `${kind}:${id}`

/** Removes what was kept next to things that are gone. */
export function forgetProperties(state: State, ...keys: string[]) {
  for (const key of keys) state.properties.delete(key)
}

export function forgetIssueProperties(state: State, issue: MockIssue) {
  forgetProperties(state, name('issue', issue.id), ...issue.comments.map((c) => name('comment', c.id)))
}

export function forgetProjectProperties(state: State, item: { project: MockProject; issues: MockIssue[]; boards: MockBoard[]; sprints: MockSprint[] }) {
  forgetProperties(state,
    name('project', item.project.id),
    ...item.issues.flatMap((i) => [name('issue', i.id), ...i.comments.map((c) => name('comment', c.id))]),
    ...item.boards.map((b) => name('board', String(b.id))),
    ...item.sprints.map((s) => name('sprint', String(s.id))))
}

function existing(state: State, kind: Kind, id: string) {
  return state.properties.get(name(kind, id))
}

function mapOf(state: State, kind: Kind, id: string) {
  const found = existing(state, kind, id)
  if (found) return found
  const made = new Map<string, unknown>()
  state.properties.set(name(kind, id), made)
  return made
}

function keyProblem(key: string) {
  const n = [...key].length
  if (!n || n > 255) return 'Use 1 to 255 characters for the property key.'
  for (const ch of key) if (/[\u0000-\u001f\u007f-\u009f]/.test(ch)) return 'A property key can’t have control characters.'
  return ''
}

function valueProblem(value: unknown) {
  if (value === undefined || value === null) return 'A property value can’t be null.'
  if (new TextEncoder().encode(JSON.stringify(value)).length > 32768) return 'A property value can have at most 32768 bytes.'
  return ''
}

const bad = (fields: Record<string, string>) => new ApiError(400, '', fields)

function keyOf(raw: string | undefined) {
  const key = raw ?? ''
  const problem = keyProblem(key)
  if (problem) throw bad({ propertyKey: problem })
  return key
}

function setProperty(state: State, kind: Kind, id: string, key: string, value: unknown) {
  const map = mapOf(state, kind, id)
  if (!map.has(key) && map.size >= 100) throw bad({ propertyKey: 'A thing can have at most 100 properties.' })
  map.set(key, value)
}

function checkRoom(state: State, kind: Kind, id: string, keys: string[]) {
  const map = existing(state, kind, id)
  const missing = keys.filter((k) => !map?.has(k)).length
  if ((map?.size ?? 0) + missing > 100) throw bad({ propertyKey: 'A thing can have at most 100 properties.' })
}

function deleteProperty(state: State, kind: Kind, id: string, key: string) {
  if (!existing(state, kind, id)?.delete(key)) throw notFound('The property')
}

function keysOf(state: State, kind: Kind, id: string) {
  return [...(existing(state, kind, id)?.keys() ?? [])].sort()
}

function propertyOf(state: State, kind: Kind, id: string, key: string) {
  const map = existing(state, kind, id)
  if (!map?.has(key)) throw notFound('The property')
  return map.get(key)
}

function asObject(value: unknown): Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value) ? value as Record<string, unknown> : {}
}

function checkMap(input: unknown, count: string) {
  const errs: Record<string, string> = {}
  const values = new Map<string, unknown>()
  const obj = asObject(input)
  const keys = Object.keys(obj)
  if (keys.length === 0) errs[count] = 'Send at least one property.'
  else if (keys.length > 10) errs.propertyKey = 'Send at most 10 properties at once.'
  for (const key of keys) {
    const problem = keyProblem(key)
    if (problem) { errs.propertyKey = problem; continue }
    const wrong = valueProblem(obj[key])
    if (wrong) { errs.value = wrong; continue }
    values.set(key, obj[key])
  }
  return { values, errs }
}

function idsOf(value: unknown) {
  return Array.isArray(value) ? value.filter((x): x is number => typeof x === 'number' && Number.isInteger(x)) : []
}

export function propertyHandlers(find: (state: State, value: string) => MockIssue | undefined): Pick<Handlers, Operations> {
  const origin = (c: { view: { api: string } }) => c.view.api.replace(/\/rest\/api\/3$/, '')
  const issueOf = ({ state, params }: Asked) => {
    const issue = find(state, params.issueIdOrKey ?? '')
    if (!issue) throw notFound('The issue')
    return issue
  }
  const commentOf = ({ state, params }: Asked) => {
    for (const issue of state.issues) {
      const comment = issue.comments.find((x) => x.id === params.commentId)
      if (comment && seesIssue(state, issue) && seesComment(state, issue, comment)) return { issue, comment }
    }
    throw notFound('The comment')
  }
  const personOf = ({ state, query }: Asked) => query.get('accountId') || state.me
  const checkPerson = (c: Asked, target: string) => {
    if (!visibleUsers(c.state).some((u) => u.accountId === target)) throw notFound('The person')
  }
  const boardOf = ({ state, params }: Asked) => {
    const b = state.boards.find((x) => String(x.id) === params.boardId)
    if (!b || !can(state, 'BROWSE_PROJECTS', b.projectId)) throw notFound('The board')
    return b
  }
  const sprintOf = ({ state, params }: Asked) => {
    const s = state.sprints.find((x) => String(x.id) === params.sprintId)
    if (!s || !can(state, 'BROWSE_PROJECTS', s.projectId)) throw notFound('The sprint')
    return s
  }
  const typeOf = ({ state, params }: Asked) => {
    const found = visibleTypes(state).find((t) => t.id === params.issueTypeId)
    if (!found) throw notFound('The issue type')
    return found
  }
  const editIssue = (state: State, issue: MockIssue) => {
    if (!can(state, 'EDIT_ISSUES', issue.projectId, state.me, issue)) throw new ApiError(403, 'You don’t have permission to make this change.')
  }
  const adminProject = (state: State, project: string) => {
    if (!can(state, 'ADMINISTER_PROJECTS', project)) throw new ApiError(403, 'You don’t have permission to make this change.')
  }
  const editable = (state: State, ids?: number[]) => state.issues.filter((i) => (!ids || ids.includes(Number(i.id))) && seesIssue(state, i) && can(state, 'EDIT_ISSUES', i.projectId, state.me, i))
  const keysReply = (base: string, keys: string[], query = '') => ({
    keys: keys.map((key) => ({ key, self: `${base}/${encodeURIComponent(key)}${query}` })),
  }) as S['PropertyKeys']

  return {
    getIssuePropertyKeys: (c) => keysReply(`${origin(c)}/rest/api/3/issue/${issueOf(c).key}/properties`, keysOf(c.state, 'issue', issueOf(c).id)),
    getIssueProperty: (c) => {
      const issue = issueOf(c)
      const key = keyOf(c.params.propertyKey)
      return { key, value: propertyOf(c.state, 'issue', issue.id, key) }
    },
    setIssueProperty: (c) => {
      const issue = issueOf(c)
      const key = keyOf(c.params.propertyKey)
      editIssue(c.state, issue)
      const wrong = valueProblem(c.body)
      if (wrong) throw bad({ value: wrong })
      setProperty(c.state, 'issue', issue.id, key, c.body)
      return { key, value: c.body }
    },
    deleteIssueProperty: (c) => {
      const issue = issueOf(c)
      const key = keyOf(c.params.propertyKey)
      editIssue(c.state, issue)
      deleteProperty(c.state, 'issue', issue.id, key)
      return undefined
    },

    getCommentPropertyKeys: (c) => {
      const { comment } = commentOf(c)
      return keysReply(`${origin(c)}/rest/api/3/comment/${comment.id}/properties`, keysOf(c.state, 'comment', comment.id))
    },
    getCommentProperty: (c) => {
      const { comment } = commentOf(c)
      const key = keyOf(c.params.propertyKey)
      return { key, value: propertyOf(c.state, 'comment', comment.id, key) }
    },
    setCommentProperty: (c) => {
      const { issue, comment } = commentOf(c)
      const key = keyOf(c.params.propertyKey)
      if (comment.author !== c.state.me || !can(c.state, 'EDIT_OWN_COMMENTS', issue.projectId, c.state.me, issue)) throw new ApiError(403, 'You don’t have permission to make this change.')
      const wrong = valueProblem(c.body)
      if (wrong) throw bad({ value: wrong })
      setProperty(c.state, 'comment', comment.id, key, c.body)
      return { key, value: c.body }
    },
    deleteCommentProperty: (c) => {
      const { issue, comment } = commentOf(c)
      const key = keyOf(c.params.propertyKey)
      if (!can(c.state, 'DELETE_ALL_COMMENTS', issue.projectId, c.state.me, issue)
        && (comment.author !== c.state.me || !can(c.state, 'DELETE_OWN_COMMENTS', issue.projectId, c.state.me, issue))) throw new ApiError(403, 'You don’t have permission to make this change.')
      deleteProperty(c.state, 'comment', comment.id, key)
      return undefined
    },

    getProjectPropertyKeys: (c) => keysReply(`${origin(c)}/rest/api/3/project/${findProject(c.state, c.params.projectIdOrKey).id}/properties`, keysOf(c.state, 'project', findProject(c.state, c.params.projectIdOrKey).id)),
    getProjectProperty: (c) => {
      const project = findProject(c.state, c.params.projectIdOrKey)
      const key = keyOf(c.params.propertyKey)
      return { key, value: propertyOf(c.state, 'project', project.id, key) }
    },
    setProjectProperty: (c) => {
      const project = findProject(c.state, c.params.projectIdOrKey)
      const key = keyOf(c.params.propertyKey)
      adminProject(c.state, project.id)
      const wrong = valueProblem(c.body)
      if (wrong) throw bad({ value: wrong })
      setProperty(c.state, 'project', project.id, key, c.body)
      return { key, value: c.body }
    },
    deleteProjectProperty: (c) => {
      const project = findProject(c.state, c.params.projectIdOrKey)
      const key = keyOf(c.params.propertyKey)
      adminProject(c.state, project.id)
      deleteProperty(c.state, 'project', project.id, key)
      return undefined
    },

    getUserPropertyKeys: (c) => {
      const target = personOf(c)
      checkPerson(c, target)
      return keysReply(`${origin(c)}/rest/api/3/user/properties`, keysOf(c.state, 'user', target), `?accountId=${encodeURIComponent(target)}`)
    },
    getUserProperty: (c) => {
      const target = personOf(c)
      checkPerson(c, target)
      const key = keyOf(c.params.propertyKey)
      return { key, value: propertyOf(c.state, 'user', target, key) }
    },
    setUserProperty: (c) => {
      const target = personOf(c)
      checkPerson(c, target)
      const key = keyOf(c.params.propertyKey)
      if (target !== c.state.me && !can(c.state, 'ADMINISTER')) throw new ApiError(403, 'You don’t have permission to make this change.')
      const wrong = valueProblem(c.body)
      if (wrong) throw bad({ value: wrong })
      setProperty(c.state, 'user', target, key, c.body)
      return { key, value: c.body }
    },
    deleteUserProperty: (c) => {
      const target = personOf(c)
      checkPerson(c, target)
      const key = keyOf(c.params.propertyKey)
      if (target !== c.state.me && !can(c.state, 'ADMINISTER')) throw new ApiError(403, 'You don’t have permission to make this change.')
      deleteProperty(c.state, 'user', target, key)
      return undefined
    },

    getIssueTypePropertyKeys: (c) => keysReply(`${origin(c)}/rest/api/3/issuetype/${typeOf(c).id}/properties`, keysOf(c.state, 'issuetype', typeOf(c).id)),
    getIssueTypeProperty: (c) => {
      const type = typeOf(c)
      const key = keyOf(c.params.propertyKey)
      return { key, value: propertyOf(c.state, 'issuetype', type.id, key) }
    },
    setIssueTypeProperty: (c) => {
      const type = typeOf(c)
      const key = keyOf(c.params.propertyKey)
      if (!can(c.state, 'ADMINISTER')) throw new ApiError(403, 'Only server administrators can change issue type properties.')
      const wrong = valueProblem(c.body)
      if (wrong) throw bad({ value: wrong })
      setProperty(c.state, 'issuetype', type.id, key, c.body)
      return { key, value: c.body }
    },
    deleteIssueTypeProperty: (c) => {
      const type = typeOf(c)
      const key = keyOf(c.params.propertyKey)
      if (!can(c.state, 'ADMINISTER')) throw new ApiError(403, 'Only server administrators can change issue type properties.')
      deleteProperty(c.state, 'issuetype', type.id, key)
      return undefined
    },

    getBoardPropertyKeys: (c) => keysReply(`${origin(c)}/rest/agile/1.0/board/${boardOf(c).id}/properties`, keysOf(c.state, 'board', String(boardOf(c).id))),
    getBoardProperty: (c) => {
      const board = boardOf(c)
      const key = keyOf(c.params.propertyKey)
      return { key, value: propertyOf(c.state, 'board', String(board.id), key) }
    },
    setBoardProperty: (c) => {
      const board = boardOf(c)
      const key = keyOf(c.params.propertyKey)
      adminProject(c.state, board.projectId)
      const wrong = valueProblem(c.body)
      if (wrong) throw bad({ value: wrong })
      setProperty(c.state, 'board', String(board.id), key, c.body)
      return { key, value: c.body }
    },
    deleteBoardProperty: (c) => {
      const board = boardOf(c)
      const key = keyOf(c.params.propertyKey)
      adminProject(c.state, board.projectId)
      deleteProperty(c.state, 'board', String(board.id), key)
      return undefined
    },

    getPropertiesKeys: (c) => keysReply(`${origin(c)}/rest/agile/1.0/sprint/${sprintOf(c).id}/properties`, keysOf(c.state, 'sprint', String(sprintOf(c).id))),
    getProperty: (c) => {
      const sprint = sprintOf(c)
      const key = keyOf(c.params.propertyKey)
      return { key, value: propertyOf(c.state, 'sprint', String(sprint.id), key) }
    },
    setProperty: (c) => {
      const sprint = sprintOf(c)
      const key = keyOf(c.params.propertyKey)
      if (!can(c.state, 'MANAGE_SPRINTS_PERMISSION', sprint.projectId)) throw new ApiError(403, 'You don’t have permission to make this change.')
      const wrong = valueProblem(c.body)
      if (wrong) throw bad({ value: wrong })
      setProperty(c.state, 'sprint', String(sprint.id), key, c.body)
      return { key, value: c.body }
    },
    deleteProperty: (c) => {
      const sprint = sprintOf(c)
      const key = keyOf(c.params.propertyKey)
      if (!can(c.state, 'MANAGE_SPRINTS_PERMISSION', sprint.projectId)) throw new ApiError(403, 'You don’t have permission to make this change.')
      deleteProperty(c.state, 'sprint', String(sprint.id), key)
      return undefined
    },

    bulkSetIssuesPropertiesList: (c) => {
      const body = asObject(c.body)
      const errs: Record<string, string> = {}
      const rawIds = body.entitiesIds
      const ids = idsOf(rawIds)
      if (!Array.isArray(rawIds) || rawIds.length === 0) errs.entitiesIds = 'Name at least one issue.'
      else if (rawIds.length > 10000) errs.entitiesIds = 'Name at most 10,000 issues.'
      else if (ids.length !== rawIds.length) errs.entitiesIds = 'Send whole issue IDs.'
      else if (new Set(ids).size !== ids.length) errs.entitiesIds = 'Name each issue once.'
      const { values, errs: problems } = checkMap(body.properties, 'properties')
      Object.assign(errs, problems)
      if (Object.keys(errs).length) throw bad(errs)
      const issues = editable(c.state, ids)
      const keys = [...values.keys()]
      for (const issue of issues) checkRoom(c.state, 'issue', issue.id, keys)
      for (const issue of issues) for (const [key, value] of values) setProperty(c.state, 'issue', issue.id, key, value)
      return undefined
    },
    bulkSetIssuePropertiesByIssue: (c) => {
      const body = asObject(c.body)
      const errs: Record<string, string> = {}
      const list = Array.isArray(body.issues) ? body.issues : []
      if (!Array.isArray(body.issues) || list.length === 0) errs.issues = 'Name at least one issue.'
      else if (list.length > 100) errs.issues = 'Name at most 100 issues.'
      const updates: { id: number; values: Map<string, unknown> }[] = []
      for (const raw of list) {
        const item = asObject(raw)
        const issueID = item.issueID
        if (typeof issueID !== 'number' || !Number.isInteger(issueID) || issueID <= 0) { errs.issueID = 'Send the ID of each issue.'; continue }
        const { values, errs: problems } = checkMap(item.properties, 'properties')
        Object.assign(errs, problems)
        if (Object.keys(problems).length === 0) updates.push({ id: issueID, values })
      }
      if (Object.keys(errs).length) throw bad(errs)
      const allowed = new Set(editable(c.state, updates.map((u) => u.id)).map((i) => Number(i.id)))
      for (const u of updates) if (allowed.has(u.id)) checkRoom(c.state, 'issue', String(u.id), [...u.values.keys()])
      for (const u of updates) if (allowed.has(u.id)) for (const [key, value] of u.values) setProperty(c.state, 'issue', String(u.id), key, value)
      return undefined
    },
    bulkDeleteIssueProperty: (c) => {
      const key = keyOf(c.params.propertyKey)
      const body = asObject(c.body)
      const hasValue = 'currentValue' in body
      const ids = idsOf(body.entityIds)
      if (ids.length === 0 && !hasValue) throw bad({ entityIds: 'Name issues or a currentValue to match.' })
      if (new Set(ids).size !== ids.length) throw bad({ entityIds: 'Name each issue once.' })
      for (const issue of editable(c.state, ids.length ? ids : undefined)) {
        const map = existing(c.state, 'issue', issue.id)
        if (!map?.has(key)) continue
        if (hasValue && JSON.stringify(map.get(key)) !== JSON.stringify(body.currentValue)) continue
        map.delete(key)
      }
      return undefined
    },
    bulkSetIssueProperty: (c) => {
      const key = keyOf(c.params.propertyKey)
      const body = asObject(c.body)
      const errs: Record<string, string> = {}
      if (body.expression !== undefined && body.expression !== null) errs.expression = 'Jira expressions are not supported here.'
      const wrong = valueProblem(body.value)
      if (wrong) errs.value = wrong
      const filter = body.filter === undefined || body.filter === null ? undefined : asObject(body.filter)
      const ids = filter ? idsOf(filter.entityIds) : []
      const hasValue = !!filter && 'currentValue' in filter
      const hasProperty = filter && typeof filter.hasProperty === 'boolean' ? filter.hasProperty : undefined
      if (!filter) errs.filter = 'Name issues or a value to match.'
      else if (ids.length === 0 && !hasValue && hasProperty === undefined) errs.filter = 'Name issues, a value to match or hasProperty.'
      else if (new Set(ids).size !== ids.length) errs.filter = 'Name each issue once.'
      else if (hasProperty === false && hasValue) errs.filter = 'currentValue needs hasProperty to be true.'
      if (Object.keys(errs).length) throw bad(errs)
      const candidates = editable(c.state, ids.length ? ids : undefined).filter((issue) => {
        const map = existing(c.state, 'issue', issue.id)
        const has = map?.has(key) ?? false
        if (hasValue && (!has || JSON.stringify(map!.get(key)) !== JSON.stringify(filter!.currentValue))) return false
        if (hasProperty === true && !has) return false
        if (hasProperty === false && has) return false
        return true
      })
      for (const issue of candidates) checkRoom(c.state, 'issue', issue.id, [key])
      for (const issue of candidates) setProperty(c.state, 'issue', issue.id, key, body.value)
      return undefined
    },
  }
}
