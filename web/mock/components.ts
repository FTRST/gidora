import type { components } from '../src/api/schema'
import { canWatch, seesIssue, type MockChange, type MockIssue, type MockProject, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { can, findProject, requireAccess } from './permissions.ts'
import type { Views } from './views.ts'

type Schemas = components['schemas']
type Rule = NonNullable<Schemas['ProjectComponent']['assigneeType']>
export type MockComponent = { id: string; projectId: string; name: string; description: string; lead?: string; rule: Rule }
type Operations = 'findComponentsForProjects' | 'createComponent' | 'getComponent' | 'updateComponent' | 'deleteComponent'
  | 'getComponentRelatedIssues' | 'getProjectComponentsPaginated' | 'getProjectComponents'

const rules: Rule[] = ['PROJECT_DEFAULT', 'COMPONENT_LEAD', 'PROJECT_LEAD', 'UNASSIGNED']
const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
const byName = (a: MockComponent, b: MockComponent) => a.name.toLowerCase().localeCompare(b.name.toLowerCase()) || Number(a.id) - Number(b.id)
export const componentsOf = (state: State, project: string) => state.components.filter((c) => c.projectId === project).sort(byName)
export const visibleComponents = (state: State) => state.components.filter((c) => canWatch(state, c.projectId, state.me)).sort(byName)
/** Several projects can use the same name. An ID wins over names. */
export function componentIds(state: State, value: string) {
  const known = visibleComponents(state)
  return known.some((c) => c.id === value) ? [value] : known.filter((c) => same(c.name, value)).map((c) => c.id)
}

/** What issues say about a component. */
export const shortComponent = (api: string, { id, name, description }: MockComponent) => ({ self: `${api}/component/${id}`, id, name, description })
const chosenBy = (state: State, c: MockComponent) => c.rule === 'COMPONENT_LEAD' ? c.lead
  : c.rule === 'PROJECT_LEAD' ? state.projects.find((p) => p.id === c.projectId)!.leadAccountId : undefined
const assignable = (state: State, project: string, id: string) => state.users.some((u) => u.accountId === id && u.active) && can(state, 'ASSIGNABLE_USER', project, id)

/** Takes a list of components or versions out of a request. Returns the IDs that the issue
 * has then, in the order of offered, and leaves them in the input for the form. */
export function chooseList<T extends { id: string; name: string }>(field: string, offered: T[], had: string[], input: Record<string, unknown>, update: Record<string, unknown>, message: string, open = (_: T) => true) {
  if (!(field in input) && !(field in update)) return had
  const bad = (text = message) => new ApiError(400, '', { [field]: text })
  const find = (value: unknown) => {
    const { id, name } = (typeof value === 'object' && value !== null ? value : {}) as { id?: unknown; name?: unknown }
    const found = offered.find((c) => (id !== undefined ? c.id === String(id) : typeof name === 'string' && same(c.name, name.trim())))
    if (!found) throw bad()
    return found
  }
  const take = (value: unknown) => {
    const found = find(value)
    if (!open(found)) throw bad()
    return found.id
  }
  const set = (value: unknown) => {
    if (value !== null && !Array.isArray(value)) throw bad()
    return new Set((value as unknown[] | null ?? []).map(take))
  }
  let chosen = field in input ? set(input[field]) : new Set(had)
  if (field in update) {
    if (field in input || !Array.isArray(update[field])) throw bad('Use one update.')
    for (const step of update[field] as Record<string, unknown>[]) {
      const [verb, ...more] = Object.keys(step ?? {})
      if (more.length || !['set', 'add', 'remove'].includes(verb!)) throw bad('Invalid update.')
      if (verb === 'set') chosen = set(step.set)
      else if (verb === 'add') chosen.add(take(step.add))
      else chosen.delete(find(step.remove).id)
    }
    delete update[field]
  }
  const ids = offered.filter((c) => chosen.has(c.id)).map((c) => c.id)
  input[field] = ids
  return ids
}
export function chooseComponents(state: State, issue: MockIssue, input: Record<string, unknown>, update: Record<string, unknown>) {
  issue.components = chooseList('components', componentsOf(state, issue.projectId), issue.components, input, update, 'Choose components of this project.')
}

/** The first person whom a component of a new issue names and who can have it. */
export function componentAssignee(state: State, issue: MockIssue) {
  return componentsOf(state, issue.projectId).filter((c) => issue.components.includes(c.id)).map((c) => chosenBy(state, c))
    .find((id) => id && assignable(state, issue.projectId, id) && seesIssue(state, { ...issue, assignee: id }, id)) ?? null
}

/** One entry for each component that an issue lost or got. */
export function componentChanges(state: State, before: MockIssue, issue: MockIssue): MockChange['items'] {
  const items = (these: MockIssue, those: MockIssue) => componentsOf(state, issue.projectId).filter((c) => these.components.includes(c.id) && !those.components.includes(c.id))
  return [
    ...items(before, issue).map((c) => ({ field: 'components', from: c.name, to: '', fromId: c.id })),
    ...items(issue, before).map((c) => ({ field: 'components', from: '', to: c.name, toId: c.id })),
  ]
}

function paged<T>(query: URLSearchParams, all: T[]) {
  const startAt = Number(query.get('startAt') ?? 0), maxResults = Math.min(100, Number(query.get('maxResults') ?? 50))
  const values = all.slice(startAt, startAt + maxResults)
  return { startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length, values }
}
function fromHere(query: URLSearchParams) {
  const source = query.get('componentSource') || 'jira'
  if (!['jira', 'auto', 'compass'].includes(source)) throw new ApiError(400, 'componentSource can be jira, compass or auto.')
  return source !== 'compass'
}
/** Those with the text of the query, in the order that it asks for. */
function selected(query: URLSearchParams, all: MockComponent[], keys: Record<string, (c: MockComponent) => string | number>) {
  const text = (query.get('query') ?? '').toLowerCase()
  const found = all.filter((c) => [c.name, c.description].some((v) => v.toLowerCase().includes(text)))
  const order = query.get('orderBy') ?? ''
  if (!order) return found
  const key = keys[order.replace(/^[-+ ]/, '')]
  if (!key) throw new ApiError(400, 'orderBy names an unknown field.')
  return found.sort((a, b) => {
    const [x, y] = [key(a), key(b)]
    return (order.startsWith('-') ? -1 : 1) * (typeof x === 'number' ? x - Number(y) : x.localeCompare(String(y)))
  })
}

export function componentHandlers(record: (state: State, issue: MockIssue, before: MockIssue) => void): Pick<Handlers, Operations> {
  function find(state: State, id: string | null | undefined) {
    const found = visibleComponents(state).find((c) => c.id === id)
    if (!found) throw notFound('The component')
    return found
  }
  const count = (state: State, c: MockComponent) => state.issues.filter((i) => i.components.includes(c.id) && !i.archived && seesIssue(state, i)).length
  function full(state: State, view: Views, c: MockComponent) {
    const person = (id?: string) => id ? view.user(state.users.find((u) => u.accountId === id)!) : undefined
    const id = chosenBy(state, c)
    const valid = id ? assignable(state, c.projectId, id) : c.rule !== 'COMPONENT_LEAD'
    return {
      ...shortComponent(view.api, c), project: state.projects.find((p) => p.id === c.projectId)!.key, projectId: Number(c.projectId),
      lead: person(c.lead), assignee: person(id), assigneeType: c.rule, isAssigneeTypeValid: valid,
      realAssigneeType: valid ? c.rule : 'PROJECT_DEFAULT' as const, realAssignee: valid ? person(id) : undefined,
    }
  }
  function read(state: State, project: MockProject, body: Schemas['ProjectComponent'], old?: MockComponent): Omit<MockComponent, 'id'> {
    const errors: Record<string, string> = {}
    const name = (body.name ?? old?.name ?? '').trim()
    const description = body.description ?? old?.description ?? ''
    const rule = body.assigneeType ?? old?.rule ?? 'PROJECT_DEFAULT'
    const lead = body.leadAccountId === undefined ? old?.lead : body.leadAccountId || undefined
    // eslint-disable-next-line no-control-regex
    if (!name || [...name].length > 255 || /[\x00-\x1f\x7f]/.test(name)) errors.name = 'Use 1 to 255 characters on one line.'
    if ([...description].length > 32767) errors.description = 'Use at most 32,767 characters.'
    if (!rules.includes(rule)) errors.assigneeType = 'Use PROJECT_DEFAULT, COMPONENT_LEAD, PROJECT_LEAD or UNASSIGNED.'
    if (body.leadUserName) errors.leadUserName = 'Use leadAccountId.'
    if (Object.keys(errors).length) throw new ApiError(400, '', errors)
    if (lead && lead !== old?.lead && !canWatch(state, project.id, lead)) throw new ApiError(400, '', { leadAccountId: 'Choose an active person who can see the project.' })
    if (componentsOf(state, project.id).some((c) => c !== old && same(c.name, name))) throw new ApiError(400, '', { name: 'Another component of the project has this name.' })
    return { projectId: project.id, name, description, rule, lead }
  }
  return {
    findComponentsForProjects: ({ state, view, query }) => {
      const names = query.getAll('projectIdsOrKeys').flatMap((v) => v.split(',')).filter(Boolean)
      const ids = names.map((name) => findProject(state, name.trim()).id)
      const all = visibleComponents(state).filter((c) => !ids.length || ids.includes(c.projectId))
      return paged(query, selected(query, all, { name: (c) => c.name.toLowerCase(), description: (c) => c.description.toLowerCase() }).map((c) => shortComponent(view.api, c)))
    },
    createComponent: ({ state, view, body }) => {
      if (body.project === undefined && body.projectId === undefined) throw new ApiError(400, '', { project: 'Name the project.' })
      const project = findProject(state, body.project ?? body.projectId)
      requireAccess(state, project.id)
      const created = { ...read(state, project, body), id: String(state.nextId++) }
      state.components.push(created)
      return full(state, view, created)
    },
    getComponent: ({ state, view, params }) => full(state, view, find(state, params.id)),
    updateComponent: ({ state, view, params, body }) => {
      const found = find(state, params.id)
      requireAccess(state, found.projectId)
      const project = findProject(state, found.projectId)
      if ((body.project !== undefined && body.project !== project.key) || (body.projectId !== undefined && String(body.projectId) !== project.id)) throw new ApiError(400, '', { project: 'A component can’t change its project.' })
      return full(state, view, Object.assign(found, read(state, project, body, found)))
    },
    deleteComponent: ({ state, params, query }) => {
      const found = find(state, params.id)
      requireAccess(state, found.projectId)
      const to = query.get('moveIssuesTo')
      const next = to ? find(state, to) : undefined
      if (next && (next === found || next.projectId !== found.projectId)) throw notFound('The component')
      for (const issue of state.issues.filter((i) => i.components.includes(found.id))) {
        const before = { ...issue }
        issue.components = [...new Set([...issue.components.filter((id) => id !== found.id), ...(next ? [next.id] : [])])]
        if (seesIssue(state, issue)) issue.updated = new Date().toISOString()
        record(state, issue, before)
      }
      state.components = state.components.filter((c) => c !== found)
      return undefined
    },
    getComponentRelatedIssues: ({ state, view, params }) => {
      const found = find(state, params.id)
      return { self: shortComponent(view.api, found).self, issueCount: count(state, found) }
    },
    getProjectComponentsPaginated: ({ state, view, params, query }) => {
      const { id } = findProject(state, params.projectIdOrKey)
      const lead = (c: MockComponent) => state.users.find((u) => u.accountId === c.lead)?.displayName.toLowerCase() ?? ''
      const found = selected(query, fromHere(query) ? componentsOf(state, id) : [], {
        name: (c) => c.name.toLowerCase(), description: (c) => c.description.toLowerCase(), issueCount: (c) => count(state, c), lead,
      })
      return paged(query, found.map((c) => ({ ...full(state, view, c), issueCount: count(state, c) })))
    },
    getProjectComponents: ({ state, view, params, query }) => {
      const { id } = findProject(state, params.projectIdOrKey)
      return (fromHere(query) ? componentsOf(state, id) : []).map((c) => full(state, view, c))
    },
  }
}
