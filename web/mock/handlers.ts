// One handler for each operation in the API contract. The types come from the
// contract, so a missing handler or a wrong shape fails type checking.
import type { components } from '../src/api/schema'
import { isBlank } from '../src/richtext/doc.ts'
import type { OperationId, Reply, RequestBody } from './contract.ts'
import type { Doc, MockFilter, MockIssue, State } from './data.ts'
import { groups, issueTypes, priorities, resolutions, roles, statusCategories, statuses } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { mockSearch, parse } from './jql.ts'
import type { Views } from './views.ts'

export interface Context<Id extends OperationId> {
  state: State
  view: Views
  params: Record<string, string>
  query: URLSearchParams
  body: RequestBody<Id>
}
export type Handlers = { [Id in OperationId]: (c: Context<Id>) => Reply<Id> }

type Any = Pick<Context<OperationId>, 'state' | 'params' | 'query'>
const newId = (state: State) => String(state.nextId++)
const now = () => new Date().toISOString()

function page<T>(query: URLSearchParams, all: T[]) {
  const startAt = Math.max(0, Number(query.get('startAt')) || 0)
  const maxResults = Math.min(100, Math.max(1, Number(query.get('maxResults')) || 50))
  const values = all.slice(startAt, startAt + maxResults)
  return { startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length, values }
}
function tokenPage(all: MockIssue[], token: string | null | undefined, max: number | string | null | undefined) {
  if (token && !/^\d+$/.test(token)) throw new ApiError(400, 'Invalid page token.')
  const start = Number(token) || 0
  const size = Math.min(100, Math.max(1, Number(max) || 50))
  const next = start + size
  return { issues: all.slice(start, next), isLast: next >= all.length, ...(next < all.length && { nextPageToken: String(next) }) }
}
const matches = (text: string | null, ...values: string[]) => values.some((v) => v.toLowerCase().includes((text ?? '').toLowerCase()))
const list = (query: URLSearchParams, name: string) => query.getAll(name).flatMap((v) => v.split(',')).filter(Boolean)

function findProject(state: State, idOrKey: unknown) {
  const p = state.projects.find((x) => x.id === String(idOrKey) || x.key === String(idOrKey) || x.formerKeys?.includes(String(idOrKey)))
  if (!p) throw notFound('The project')
  return p
}
const keyTaken = (state: State, key: unknown, except?: string) =>
  state.projects.some((p) => p.id !== except && (p.key === key || p.formerKeys?.includes(String(key))))
const projectOf = ({ state, params }: Any) => findProject(state, params.projectIdOrKey)
function issueOf({ state, params }: Any) {
  const [projectKey, number] = String(params.issueIdOrKey).split('-')
  const moved = number && state.projects.find((p) => p.formerKeys?.includes(projectKey!))
  if (moved) params.issueIdOrKey = `${moved.key}-${number}`
  const i = state.issues.find((x) => x.id === params.issueIdOrKey || x.key === params.issueIdOrKey)
  if (!i) throw notFound('The issue')
  return i
}
function commentOf(c: Any) {
  const found = issueOf(c).comments.find((x) => x.id === c.params.id)
  if (!found) throw notFound('The comment')
  return found
}
function filterOf({ state, params }: Any) {
  const f = state.filters.find((x) => x.owner === state.me && x.id === params.id)
  if (!f) throw notFound('The filter')
  return f
}
function boardOf({ state, params }: Any) {
  const b = state.boards.find((x) => String(x.id) === params.boardId)
  if (!b) throw notFound('The board')
  return b
}
function userOf(state: State, accountId: string | null | undefined) {
  const u = state.users.find((x) => x.accountId === accountId)
  if (!u) throw notFound('The user')
  return u
}

function search(state: State, jql: string | null | undefined) {
  return mockSearch(state, jql ?? '')
}

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null
/** Reads { id } or { name } and checks it against a fixed list. */
function choose(value: unknown, from: { id: string; name: string }[], field: string, fallback: string) {
  if (value === undefined || value === null) return fallback
  const found = isObject(value) && from.find((x) => x.id === String(value.id) || x.name === value.name)
  if (!found) throw new ApiError(400, '', { [field]: 'Choose one of the listed values.' })
  return found.id
}
/** Adds what is different from before to the issue's history, as one entry. */
function record(state: State, issue: MockIssue, before: MockIssue) {
  const nameOf = (list: { id: string; name: string }[], id: string) => list.find((x) => x.id === id)!.name
  const read: Record<string, (i: MockIssue) => string> = {
    summary: (i) => i.summary,
    issuetype: (i) => nameOf(issueTypes, i.typeId),
    status: (i) => nameOf(statuses, i.statusId),
    priority: (i) => nameOf(priorities, i.priorityId),
    assignee: (i) => state.users.find((u) => u.accountId === i.assignee)?.displayName ?? '',
    labels: (i) => i.labels.join(' '),
    duedate: (i) => i.duedate ?? '',
  }
  const items = Object.entries(read).map(([field, text]) => ({ field, from: text(before), to: text(issue) })).filter((x) => x.from !== x.to)
  if (JSON.stringify(issue.description) !== JSON.stringify(before.description)) items.push({ field: 'description', from: '', to: '' })
  if (items.length > 0) issue.changes.push({ id: newId(state), author: state.me, created: now(), items })
}
function applyFields(state: State, issue: MockIssue, input: Record<string, unknown> = {}) {
  const before = { ...issue }
  if ('summary' in input) {
    const summary = typeof input.summary === 'string' ? input.summary.trim() : ''
    if (!summary) throw new ApiError(400, '', { summary: 'Enter a summary.' })
    if (summary.length > 255) throw new ApiError(400, '', { summary: 'Use 255 characters or fewer.' })
    issue.summary = summary
  }
  if ('description' in input) {
    const d = input.description
    if (d !== null && !(isObject(d) && d.type === 'doc' && Array.isArray(d.content))) throw new ApiError(400, '', { description: 'Use the rich text document format.' })
    issue.description = d as Doc | null
  }
  if ('issuetype' in input) issue.typeId = choose(input.issuetype, issueTypes, 'issuetype', issue.typeId)
  if ('priority' in input) issue.priorityId = choose(input.priority, priorities, 'priority', issue.priorityId)
  if ('assignee' in input) assign(state, issue, isObject(input.assignee) ? String(input.assignee.accountId ?? input.assignee.id) : null)
  if ('labels' in input) {
    if (!Array.isArray(input.labels) || input.labels.some((l) => typeof l !== 'string' || /\s/.test(l))) throw new ApiError(400, '', { labels: 'Labels can’t contain spaces.' })
    issue.labels = input.labels as string[]
  }
  if ('duedate' in input) issue.duedate = (input.duedate as string | null) || null
  issue.updated = now()
  record(state, issue, before)
}
function assign(state: State, issue: MockIssue, accountId: string | null) {
  const next = accountId ? state.users.find((u) => u.accountId === accountId && u.active) : undefined
  if (accountId && !next) throw new ApiError(400, '', { assignee: 'Choose someone who can be assigned.' })
  issue.assignee = next?.accountId ?? null
  issue.updated = now()
}
/** Moves issues next to another one. The order of state.issues is the rank. */
function rank(state: State, keys: string[] = [], before?: string, after?: string) {
  const find = (key: string) => state.issues.find((i) => i.key === key || i.id === key)
  const moving = keys.map((key) => {
    const issue = find(key)
    if (!issue) throw notFound('The issue')
    return issue
  })
  const target = before ?? after
  if (!target) return moving
  const anchor = find(target)
  if (!anchor || moving.includes(anchor)) throw new ApiError(400, 'Choose another issue to rank against.')
  const rest = state.issues.filter((i) => !moving.includes(i))
  rest.splice(rest.indexOf(anchor) + (before ? 0 : 1), 0, ...moving)
  state.issues = rest
  return moving
}
function boardIssues(c: Any) {
  const board = boardOf(c)
  if (c.query.has('jql')) throw new ApiError(400, 'Board issues cannot be filtered with jql yet.')
  if (c.query.has('startAt')) throw new ApiError(400, 'Use nextPageToken instead of startAt for board issues.')
  const token = c.query.get('nextPageToken')
  const max = c.query.get('maxResults')
  for (const value of [token, max]) {
    if (value !== null && (!/^\d+$/.test(value) || Number(value) < 1)) throw new ApiError(400, 'Use a positive whole number.')
  }
  const size = Math.min(100, Number(max ?? 50))
  const number = (i: MockIssue) => Number(i.key.split('-')[1])
  const all = c.state.issues.filter((i) => i.projectId === board.projectId)
  // The mock also lets later items rank issues explicitly.
  const after = all.findIndex((i) => number(i) === Number(token))
  const found = after >= 0 ? all.slice(after + 1) : all.filter((i) => number(i) > Number(token))
  const issues = found.slice(0, size)
  return { issues, isLast: found.length <= size, ...(found.length > size && { nextPageToken: String(number(issues[size - 1]!)) }) }
}

const schema = (type: string, system: string, items?: string) => ({ type, system, ...(items && { items }) })
function editableFields(view: Views) {
  return [
    { key: 'summary', name: 'Summary', required: true, operations: ['set'], schema: schema('string', 'summary') },
    { key: 'issuetype', name: 'Issue type', required: true, operations: ['set'], schema: schema('issuetype', 'issuetype'), allowedValues: issueTypes.map((t) => view.issueType(t.id)) },
    { key: 'description', name: 'Description', required: false, operations: ['set'], schema: schema('string', 'description') },
    { key: 'priority', name: 'Priority', required: false, operations: ['set'], schema: schema('priority', 'priority'), allowedValues: priorities.map((p) => view.priority(p.id)), hasDefaultValue: true, defaultValue: view.priority('3') },
    { key: 'assignee', name: 'Assignee', required: false, operations: ['set'], schema: schema('user', 'assignee') },
    { key: 'labels', name: 'Labels', required: false, operations: ['add', 'set', 'remove'], schema: schema('array', 'labels', 'string') },
    { key: 'duedate', name: 'Due date', required: false, operations: ['set'], schema: schema('date', 'duedate') },
  ]
}
const readOnlyFields = [
  { key: 'project', name: 'Project', schema: schema('project', 'project') },
  { key: 'status', name: 'Status', schema: schema('status', 'status') },
  { key: 'resolution', name: 'Resolution', schema: schema('resolution', 'resolution') },
  { key: 'reporter', name: 'Reporter', schema: schema('user', 'reporter') },
  { key: 'created', name: 'Created', schema: schema('datetime', 'created') },
  { key: 'updated', name: 'Updated', schema: schema('datetime', 'updated') },
]

function saveFilter(state: State, filter: MockFilter, body: components['schemas']['Filter']) {
  if (!body || typeof body.name !== 'string' || (body.jql != null && typeof body.jql !== 'string') ||
      (body.description != null && typeof body.description !== 'string') || (body.favourite != null && typeof body.favourite !== 'boolean')) {
    throw new ApiError(400, 'Invalid filter.')
  }
  for (const key of ['sharePermissions', 'editPermissions', 'sharedUsers', 'subscriptions']) {
    if (Object.hasOwn(body, key)) throw new ApiError(400, '', { [key]: 'Filters are private.' })
  }
  const name = body.name?.trim()
  const own = state.filters.filter((f) => f.owner === state.me)
  if (!name || [...name].length > 255 || own.some((f) => f !== filter && f.name.toLowerCase() === name.toLowerCase())) {
    throw new ApiError(400, '', { name: 'Choose a different name.' })
  }
  if (!own.includes(filter) && own.length >= 500) throw new ApiError(400, '', { filter: 'Too many filters.' })
  if (body.jql != null) {
    try {
      parse(body.jql)
    } catch (error) {
      if (!(error instanceof ApiError)) throw error
      throw new ApiError(400, '', { jql: error.message })
    }
  }
  Object.assign(filter, { name, description: body.description ?? filter.description, jql: body.jql ?? filter.jql, favourite: body.favourite ?? filter.favourite })
}

function myFilters(state: State, query = new URLSearchParams()) {
  for (const field of ['startAt', 'maxResults']) {
    if (query.has(field) && !/^\d+$/.test(query.get(field)!)) throw new ApiError(400, 'Invalid page.')
  }
  const sort = query.get('orderBy') || 'name'
  const key = sort.replace(/^[+-]/, '')
  const ids = query.getAll('id').flatMap((id) => id.split(','))
  const sub = query.get('isSubstringMatch') ?? 'false'
  if (!['name', 'id', 'owner', 'description', 'is_shared', 'is_favourite', 'favourite_count'].includes(key) ||
      !['true', 'false'].includes(sub) || ids.some((id) => !/^\d+$/.test(id))) throw new ApiError(400, 'Invalid filter search.')
  const name = query.get('filterName')?.toLowerCase()
  const owner = query.get('owner')?.toLowerCase()
  const account = query.get('accountId')
  if (['groupId', 'groupname', 'projectId'].some((k) => query.has(k)) || (account && account !== state.me) ||
      (owner && owner !== userOf(state, state.me).displayName.toLowerCase())) return []
  const value = (f: MockFilter) => {
    if (key === 'id') return Number(f.id)
    if (key === 'name' || key === 'description') return f[key].toLowerCase()
    return key === 'is_favourite' || key === 'favourite_count' ? Number(f.favourite) : 0
  }
  return state.filters.filter((f) => f.owner === state.me && (!ids.length || ids.includes(f.id)) &&
    (!name || (sub === 'true' ? matches(name, f.name) : f.name.toLowerCase() === name))).sort((a, b) => {
    const x = value(a), y = value(b)
    return x === y ? Number(a.id) - Number(b.id) : (x < y ? -1 : 1) * (sort.startsWith('-') ? -1 : 1)
  })
}

const session = ({ state, view }: Pick<Context<OperationId>, 'state' | 'view'>) =>
  state.signedIn ? { signedIn: true, administrator: true, user: view.user(userOf(state, state.me)) } : { signedIn: false, administrator: false }

export const handlers: Handlers = {
  // Starts signed in. Any password works for a made-up person's email address.
  getSession: session,
  signIn: (c) => {
    const found = c.state.users.find((u) => u.active && u.emailAddress === c.body.email.trim().toLowerCase())
    if (!found || !c.body.password) throw new ApiError(401, 'The email address or password is wrong.')
    Object.assign(c.state, { me: found.accountId, signedIn: true })
    return session(c)
  },
  signOut: ({ state }) => {
    state.signedIn = false
    return undefined
  },
  getApiTokens: ({ state }) => state.tokens,
  createApiToken: ({ state, body }) => {
    if (!body.name?.trim()) throw new ApiError(400, '', { name: 'Enter a name of up to 100 characters.' })
    const id = newId(state)
    state.tokens.unshift({ id, name: body.name.trim(), created: now(), lastUsed: null })
    return { id, name: body.name.trim(), token: `gidora_MOCK${id}` }
  },
  deleteApiToken: ({ state, params }) => {
    if (!state.tokens.some((x) => x.id === params.tokenId)) throw notFound('The API token')
    state.tokens = state.tokens.filter((x) => x.id !== params.tokenId)
    return undefined
  },
  getProjectMembers: (c) => {
    const { id } = projectOf(c)
    return c.state.users.filter((u) => [...c.state.roleMembers].some((m) => m.startsWith(`${id}/`) && m.endsWith(`/${u.accountId}`))).map(c.view.user)
  },
  addProjectMember: (c) => {
    c.state.roleMembers.add(`${projectOf(c).id}/2/${userOf(c.state, c.params.accountId).accountId}`)
    return undefined
  },
  removeProjectMember: (c) => {
    const { id, leadAccountId } = projectOf(c)
    if (c.params.accountId === leadAccountId) throw new ApiError(400, 'The project lead can’t be removed. Choose another lead first.')
    const theirs = [...c.state.roleMembers].filter((m) => m.startsWith(`${id}/`) && m.endsWith(`/${c.params.accountId}`))
    if (theirs.length === 0) throw notFound('The person')
    for (const m of theirs) c.state.roleMembers.delete(m)
    return undefined
  },

  getServerInfo: ({ view }) => ({
    baseUrl: view.api.replace('/rest/api/3', ''),
    version: '0.1.0',
    versionNumbers: [0, 1, 0],
    deploymentType: 'Cloud',
    serverTime: now(),
    serverTitle: 'Gidora (mock)',
  }),
  getCurrentUser: ({ state, view }) => view.user(userOf(state, state.me)),

  searchProjects: ({ state, view, query }) => page(query, state.projects.filter((p) => matches(query.get('query'), p.name, p.key)).map(view.project)),
  createProject: ({ state, view, body }) => {
    const errors: Record<string, string> = {}
    if (!body.name?.trim()) errors.projectName = 'Enter a name.'
    if (!/^[A-Z][A-Z0-9]{1,9}$/.test(body.key ?? '')) errors.projectKey = 'Use 2 to 10 capital letters or digits, starting with a letter.'
    else if (keyTaken(state, body.key)) errors.projectKey = 'Another project uses this key.'
    if (Object.keys(errors).length > 0) throw new ApiError(400, '', errors)
    const lead = userOf(state, body.leadAccountId ?? state.me)
    const id = newId(state)
    state.projects.push({ id, key: body.key, name: body.name.trim(), description: body.description ?? '', leadAccountId: lead.accountId })
    state.boards.push({ id: Number(newId(state)), name: body.name.trim(), type: 'kanban', projectId: id })
    state.roleMembers.add(`${id}/1/${lead.accountId}`)
    return { id: Number(id), key: body.key, self: `${view.api}/project/${id}` }
  },
  getProject: (c) => c.view.project(projectOf(c)),
  updateProject: (c) => {
    const p = projectOf(c)
    const { key } = c.body
    if (key && key !== p.key) {
      if (keyTaken(c.state, key, p.id)) throw new ApiError(400, '', { projectKey: 'Another project uses this key.' })
      p.formerKeys = [...(p.formerKeys ?? []).filter((k) => k !== key), p.key]
      p.key = key
      for (const i of c.state.issues) if (i.projectId === p.id) i.key = i.key.replace(/^[^-]+/, key)
    }
    if (c.body.name !== undefined) {
      p.name = c.body.name
      const board = c.state.boards.find((b) => b.projectId === p.id)
      if (board) board.name = p.name
    }
    if (c.body.description !== undefined) p.description = c.body.description
    if (c.body.leadAccountId) p.leadAccountId = userOf(c.state, c.body.leadAccountId).accountId
    return c.view.project(p)
  },
  deleteProject: (c) => {
    const { state } = c
    const { id } = projectOf(c)
    state.projects = state.projects.filter((p) => p.id !== id)
    state.issues = state.issues.filter((i) => i.projectId !== id)
    state.boards = state.boards.filter((b) => b.projectId !== id)
    return undefined
  },

  createIssue: ({ state, view, body }) => {
    const input = body.fields ?? {}
    if (!isObject(input.project)) throw new ApiError(400, '', { project: 'Choose a project.' })
    const project = findProject(state, input.project.id ?? input.project.key)
    if (!input.issuetype) throw new ApiError(400, '', { issuetype: 'Choose an issue type.' })
    const last = Math.max(0, ...state.issues.filter((i) => i.projectId === project.id).map((i) => Number(i.key.split('-')[1])))
    const time = now()
    const issue: MockIssue = {
      id: newId(state), key: `${project.key}-${last + 1}`, projectId: project.id, typeId: '1', statusId: '1', priorityId: '3',
      summary: '', description: null, assignee: null, reporter: state.me, labels: [], created: time, updated: time, duedate: null,
      inBacklog: false, comments: [], changes: [],
    }
    applyFields(state, issue, { summary: '', ...input })
    issue.changes = []
    state.issues.push(issue)
    return { id: issue.id, key: issue.key, self: `${view.api}/issue/${issue.id}` }
  },
  getIssue: (c) => c.view.issue(issueOf(c), list(c.query, 'fields')),
  editIssue: (c) => {
    applyFields(c.state, issueOf(c), c.body.fields)
    return undefined
  },
  deleteIssue: (c) => {
    const issue = issueOf(c)
    c.state.issues = c.state.issues.filter((i) => i !== issue)
    return undefined
  },
  assignIssue: (c) => {
    const issue = issueOf(c)
    const before = { ...issue }
    assign(c.state, issue, c.body.accountId ?? null)
    record(c.state, issue, before)
    return undefined
  },
  getEditIssueMeta: (c) => {
    issueOf(c)
    return { fields: Object.fromEntries(editableFields(c.view).map((f) => [f.key, f])) }
  },
  getCreateIssueMetaIssueTypes: (c) => {
    projectOf(c)
    const { values, startAt, maxResults, total } = page(c.query, issueTypes.map((t) => c.view.issueType(t.id)))
    return { issueTypes: values, startAt, maxResults, total }
  },
  getCreateIssueMetaIssueTypeId: (c) => {
    projectOf(c)
    if (!issueTypes.some((t) => t.id === c.params.issueTypeId)) throw notFound('The issue type')
    const { values, startAt, maxResults, total } = page(c.query, editableFields(c.view).map((f) => ({ ...f, fieldId: f.key })))
    return { fields: values, startAt, maxResults, total }
  },

  getComments: (c) => {
    const issue = issueOf(c)
    const { values, startAt, maxResults, total } = page(c.query, (c.query.get('orderBy') === '-created' ? issue.comments.toReversed() : issue.comments).map((x) => c.view.comment(issue, x)))
    return { comments: values, startAt, maxResults, total }
  },
  addComment: (c) => {
    const issue = issueOf(c)
    const time = now()
    const comment = { id: newId(c.state), author: c.state.me, body: commentBody(c.body), created: time, updated: time }
    issue.comments.push(comment)
    issue.updated = time
    return c.view.comment(issue, comment)
  },
  getComment: (c) => c.view.comment(issueOf(c), commentOf(c)),
  updateComment: (c) => {
    const comment = commentOf(c)
    if (comment.author !== c.state.me) throw new ApiError(403, 'Only its author can edit a comment.')
    comment.body = commentBody(c.body)
    comment.updated = issueOf(c).updated = now()
    return c.view.comment(issueOf(c), comment)
  },
  deleteComment: (c) => {
    const issue = issueOf(c)
    const comment = commentOf(c)
    issue.comments = issue.comments.filter((x) => x !== comment)
    issue.updated = now()
    return undefined
  },
  getChangeLogs: (c) => page(c.query, issueOf(c).changes.map(c.view.change)),

  getTransitions: (c) => {
    const issue = issueOf(c)
    return {
      transitions: statuses
        .filter((s) => s.id !== issue.statusId)
        .map((s) => ({ id: s.id, name: s.name, to: c.view.status(s.id), hasScreen: false, isGlobal: true, isInitial: false, isAvailable: true, isConditional: false })),
    }
  },
  doTransition: (c) => {
    const issue = issueOf(c)
    const next = statuses.find((s) => s.id === c.body.transition?.id && s.id !== issue.statusId)
    if (!next) throw new ApiError(400, 'This status change is not available.')
    const before = { ...issue }
    issue.statusId = next.id
    issue.updated = now()
    record(c.state, issue, before)
    return undefined
  },

  parseJqlQueries: ({ body, state, query }) => {
    if (!body.queries?.length || body.queries.length > 100 || body.queries.includes('')) throw new ApiError(400, 'Invalid queries.')
    const validation = query.get('validation') ?? 'strict'
    if (!['strict', 'none', 'warn'].includes(validation)) throw new ApiError(400, 'Invalid validation mode.')
    return { queries: body.queries.map((query) => {
      if (validation === 'none') return { query, structure: parse(query) }
      try {
        return { query, structure: parse(query, state) }
      } catch (error) {
        if (validation !== 'warn' || !(error instanceof ApiError)) throw error
        return { query, structure: parse(query), warnings: [error.message] }
      }
    }) }
  },
  searchAndReconsileIssuesUsingJql: ({ state, view, query }) => {
    const { issues, ...rest } = tokenPage(search(state, query.get('jql')), query.get('nextPageToken'), query.get('maxResults'))
    const fields = list(query, 'fields')
    return { ...rest, issues: issues.map((i) => fields.length ? view.issue(i, fields) : { id: i.id }) }
  },
  searchAndReconsileIssuesUsingJqlPost: ({ state, view, body }) => {
    const { issues, ...rest } = tokenPage(search(state, body.jql), body.nextPageToken, body.maxResults)
    return { ...rest, issues: issues.map((i) => body.fields?.length ? view.issue(i, body.fields) : { id: i.id }) }
  },
  countIssues: ({ state, body }) => ({ count: search(state, body.jql).length }),

  createFilter: ({ state, view, body }) => {
    const filter: MockFilter = { id: newId(state), name: '', description: '', jql: '', owner: state.me, favourite: false }
    saveFilter(state, filter, body)
    state.filters.push(filter)
    return view.filter(filter)
  },
  getFilter: (c) => c.view.filter(filterOf(c)),
  updateFilter: (c) => {
    const filter = filterOf(c)
    saveFilter(c.state, filter, c.body)
    return c.view.filter(filter)
  },
  deleteFilter: (c) => {
    const filter = filterOf(c)
    c.state.filters = c.state.filters.filter((f) => f !== filter)
    return undefined
  },
  getMyFilters: ({ state, view }) => myFilters(state).map(view.filter),
  getFavouriteFilters: ({ state, view }) => myFilters(state).filter((f) => f.favourite).map(view.filter),
  getFiltersPaginated: ({ state, view, query }) => {
    const all = myFilters(state, query)
    const startAt = Number(query.get('startAt'))
    const maxResults = Math.min(100, Number(query.get('maxResults') ?? 50))
    const values = all.slice(startAt, startAt + maxResults).map((f) => {
      const { id, name, description, jql, owner, favourite, favouritedCount, self, viewUrl } = view.filter(f)
      return { id, name, description, jql, owner, favourite, favouritedCount, self, viewUrl }
    })
    return { startAt, maxResults, values, total: all.length, isLast: startAt + values.length >= all.length }
  },
  setFavouriteForFilter: (c) => {
    const filter = filterOf(c)
    filter.favourite = true
    return c.view.filter(filter)
  },
  deleteFavouriteForFilter: (c) => {
    const filter = filterOf(c)
    filter.favourite = false
    return c.view.filter(filter)
  },

  getFields: ({ view }) =>
    [...editableFields(view), ...readOnlyFields].map((f) => ({
      id: f.key, key: f.key, name: f.name, custom: false, navigable: true, orderable: 'operations' in f, searchable: true, clauseNames: [f.key], schema: f.schema,
    })),
  getIssueAllTypes: ({ view }) => issueTypes.map((t) => view.issueType(t.id)),
  searchPriorities: ({ view, query }) => page(query, priorities.map((p) => view.priority(p.id))),
  searchResolutions: ({ view, query }) => page(query, resolutions.map((r) => ({ ...r, self: `${view.api}/resolution/${r.id}`, default: r.id === '1' }))),
  getStatuses: ({ view }) => statuses.map((s) => view.status(s.id)),
  getStatusCategories: ({ view }) => statusCategories.map((c) => view.category(c.id)),
  getAllStatuses: (c) => {
    projectOf(c)
    return issueTypes.map((t) => ({ id: t.id, name: t.name, self: `${c.view.api}/issuetype/${t.id}`, subtask: false, statuses: statuses.map((s) => c.view.status(s.id)) }))
  },
  getAllLabels: ({ state, query }) => page(query, [...new Set(state.issues.flatMap((i) => i.labels))].sort()),

  getUser: ({ state, view, query }) => view.user(userOf(state, query.get('accountId'))),
  findUsers: ({ state, view, query }) => page(query, people(state, query)).values.map(view.user),
  findAssignableUsers: ({ state, view, query }) => page(query, people(state, query).filter((u) => u.active)).values.map(view.user),
  getAllUsers: ({ state, view, query }) => page(query, state.users).values.map(view.user),
  findGroups: ({ query }) => {
    const found = groups.filter((g) => matches(query.get('query'), g.name))
    return { header: `${found.length} of ${groups.length}`, total: found.length, groups: found.map((g) => ({ ...g, html: g.name, labels: [] })) }
  },
  bulkGetGroups: ({ view, query }) => page(query, groups.map(view.group)),
  getUsersFromGroup: ({ state, view, query }) => {
    const group = groups.find((g) => g.groupId === query.get('groupId') || g.name === query.get('groupname'))
    if (!group) throw notFound('The group')
    const members = group.name === 'everyone' ? state.users : state.users.filter((u) => u.accountId === state.me)
    return page(query, members.filter((u) => u.active || query.get('includeInactiveUsers') === 'true').map(view.userDetails))
  },
  getMyPermissions: ({ query }) => ({
    permissions: Object.fromEntries(
      list(query, 'permissions').map((key, i) => [key, { id: String(i + 1), key, name: key, type: 'PROJECT' as const, description: '', havePermission: true }]),
    ),
  }),

  createUser: ({ state, view, body }) => {
    if (!/^\S+@\S+$/.test(body.emailAddress)) throw new ApiError(400, '', { emailAddress: 'Enter an email address.' })
    if (state.users.some((u) => u.emailAddress === body.emailAddress)) throw new ApiError(400, '', { emailAddress: 'Someone already uses this address.' })
    const user = { accountId: `user-${newId(state)}`, displayName: body.emailAddress.split('@')[0]!, emailAddress: body.emailAddress, active: true }
    state.users.push(user)
    return view.user(user)
  },
  getAllProjectRoles: ({ view }) => roles.map((r) => ({ ...r, self: `${view.api}/role/${r.id}` })),
  getProjectRoles: (c) => {
    const { id } = projectOf(c)
    return Object.fromEntries(roles.map((r) => [r.name, `${c.view.api}/project/${id}/role/${r.id}`]))
  },
  getProjectRole: (c) => c.view.role(projectOf(c).id, Number(c.params.id)),
  addActorUsers: (c) => {
    const { id } = projectOf(c)
    const roleId = Number(c.params.id)
    c.view.role(id, roleId)
    for (const accountId of c.body.user ?? []) c.state.roleMembers.add(`${id}/${roleId}/${userOf(c.state, accountId).accountId}`)
    return c.view.role(id, roleId)
  },
  deleteActor: (c) => {
    if (!c.state.roleMembers.delete(`${projectOf(c).id}/${c.params.id}/${c.query.get('user')}`)) throw notFound('The role member')
    return undefined
  },

  getAllBoards: ({ state, view, query }) => {
    const wanted = query.get('projectKeyOrId')
    const projectId = (key: string) => state.projects.find((p) => p.key === key || p.id === key || p.formerKeys?.includes(key))?.id
    const project = wanted && projectId(wanted)
    const location = query.get('projectLocation')
    const located = location && projectId(location)
    const types = list(query, 'projectTypeLocation')
    const other = query.has('accountIdLocation') || (!!types.length && !types.includes('software'))
    const negate = query.get('negateLocationFiltering') === 'true' && !!(location || other || types.length)
    const order = query.get('orderBy')?.trim() || 'name'
    if (!['name', '+name', '-name'].includes(order)) throw new ApiError(400, 'Choose a board name order.')
    const found = state.boards.filter((b) => (!wanted || project === b.projectId)
      && ((!other && (!location || located === b.projectId)) !== negate) && matches(query.get('name'), b.name)
      && (!query.has('type') || query.get('type') === b.type) && !query.has('filterId'))
    found.sort((a, b) => (order === '-name' ? -1 : 1) * a.name.localeCompare(b.name) || a.id - b.id)
    return page(query, found.map(view.board))
  },
  createBoard: ({ state, view, body }) => {
    if (!body.name?.trim()) throw new ApiError(400, 'Enter a name.')
    const project = findProject(state, body.location?.projectKeyOrId)
    const board = { id: Number(newId(state)), name: body.name.trim(), type: body.type ?? 'kanban', projectId: project.id }
    state.boards.push(board)
    return view.board(board)
  },
  getBoard: (c) => c.view.board(boardOf(c)),
  deleteBoard: (c) => {
    const board = boardOf(c)
    c.state.boards = c.state.boards.filter((b) => b !== board)
    return undefined
  },
  getConfiguration: (c) => {
    const { id, self, name, type, location } = c.view.board(boardOf(c))
    return {
      id, self, name, type, location: { type: 'project', projectKeyOrId: location.projectKey },
      columnConfig: { constraintType: 'none', columns: statuses.map((s) => ({ name: s.name, statuses: [{ id: s.id, self: `${c.view.api}/status/${s.id}` }] })) },
    }
  },
  getIssuesForBoardJSIS: (c) => {
    const { issues, ...rest } = boardIssues(c)
    return { ...rest, issues: issues.map((i) => c.view.issue(i, list(c.query, 'fields'))) }
  },
  getIssuesForBacklogJSIS: (c) => {
    const board = boardOf(c)
    const matches = new Set(search(c.state, c.query.get('jql')))
    const found = c.state.issues.filter((i) => matches.has(i) && i.projectId === board.projectId && i.inBacklog)
    const { issues, ...rest } = tokenPage(found, c.query.get('nextPageToken'), c.query.get('maxResults'))
    return { ...rest, issues: issues.map((i) => c.view.issue(i, list(c.query, 'fields'))) }
  },
  rankIssues: ({ state, body }) => {
    rank(state, body.issues, body.rankBeforeIssue, body.rankAfterIssue)
    return undefined
  },
  moveIssuesToBacklogForBoard: (c) => {
    boardOf(c)
    for (const i of rank(c.state, c.body.issues, c.body.rankBeforeIssue, c.body.rankAfterIssue)) i.inBacklog = true
    return undefined
  },
  moveIssuesToBoard: (c) => {
    boardOf(c)
    for (const i of rank(c.state, c.body.issues, c.body.rankBeforeIssue, c.body.rankAfterIssue)) i.inBacklog = false
    return undefined
  },
}

function commentBody({ body, ...rest }: { body?: unknown }): Doc {
  const other = Object.keys(rest)[0]
  if (other) throw new ApiError(400, '', { [other]: 'This field doesn’t exist or can’t be set.' })
  if (!isObject(body) || body.type !== 'doc' || !Array.isArray(body.content) || isBlank(body as unknown as Doc)) throw new ApiError(400, '', { body: 'Enter a comment.' })
  return body as unknown as Doc
}
const people = (state: State, query: URLSearchParams) =>
  state.users.filter((u) => (query.has('accountId') ? u.accountId === query.get('accountId') : matches(query.get('query'), u.displayName, u.emailAddress)))
