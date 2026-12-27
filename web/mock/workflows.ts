import { randomUUID } from 'node:crypto'
import type { components } from '../src/api/schema'
import { parseActions } from './actions.ts'
import type { Handlers } from './handlers.ts'
import { defaultFlow, categoryOf, type Flow, type MockIssue, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { can } from './permissions.ts'
import { condition, needs } from './rules.ts'

type S = components['schemas']
type Status = State['statuses'][number]
export type RecordChange = (state: State, issue: MockIssue, before: MockIssue) => void
const scope = { type: 'GLOBAL' as const }
const categories = { TODO: 2, IN_PROGRESS: 4, DONE: 3 }
export const lookup = (s: State, id: string) => s.statuses.find((x) => x.id === id)!
export const present = ({ id, name, description, category }: Status) => ({
  id, name, description, scope, statusCategory: (Object.keys(categories) as (keyof typeof categories)[]).find((k) => categories[k] === category)!,
})
export function admin(s: State) {
  if (!s.admins.has(s.me)) throw new ApiError(403, 'Only server administrators can do this.')
}
export function flow(s: State, id: string) {
  const f = s.workflows.find((w) => w.id === id)
  if (!f) throw notFound('The workflow')
  return f
}
export const schemeOf = (s: State, p: string) => s.workflowSchemes.find(x => x.id === (s.assignedSchemes.get(p) ?? '1'))!
export const flowOf = (s: State, p: string, k = '') => flow(s, schemeOf(s, p).types[k] ?? schemeOf(s, p).flow)
export function uses(s: State, p: string, f: Flow) {
  return flowOf(s, p) === f || Object.values(schemeOf(s, p).types).includes(f.id)
}
function assignment(s: State, p: string) {
  const scheme = schemeOf(s, p)
  return { schemeId: scheme.id, issueTypeMappings: scheme.types }
}
export const columns = (s: State, p: string) => [...new Set([flowOf(s, p), ...Object.values(schemeOf(s, p).types).map(id => flow(s, id))].flatMap(f => f.statuses.map(x => lookup(s, x.statusReference))))]
/** The moves from the current status, if the person who is signed in can change it. */
const ways = (s: State, i: MockIssue) => !can(s, 'TRANSITION_ISSUES', i.projectId, s.me, i) ? [] : flowOf(s, i.projectId, i.typeId).transitions.filter((t) =>
  t.toStatusReference !== i.statusId && (t.type === 'GLOBAL' || t.links?.some((l) => l.fromStatusReference === i.statusId)))
export const offered = (s: State, i: MockIssue) => ways(s, i).filter((t) => !needs(s, i, t.conditions).length)
export const unavailable = (s: State, i: MockIssue) => ways(s, i).map((t) => ({ ...t, needs: needs(s, i, t.conditions) })).filter((t) => t.needs.length)
export function details(s: State, flows: Flow[]) {
  const ids = new Set(flows.flatMap((f) => f.statuses.map((x) => x.statusReference)))
  return {
    workflows: flows.map((f) => ({ ...f, scope, isEditable: true })),
    statuses: [...ids].map((id) => ({ ...present(lookup(s, id)), statusReference: id })),
  }
}

export function snapshot(s: State, f: Flow) {
  const entries = s.workflowHistory.get(f.id) ?? []
  const document = structuredClone({ workflows: [{ ...f, scope }], statuses: details(s, [f]).statuses })
  const version = f.version.versionNumber
  s.workflowHistory.set(f.id, [{ version, writtenAt: new Date().toISOString(), document }, ...entries.filter(e => e.version !== version)].slice(0, 20))
}

function page<T>(q: URLSearchParams, all: T[], limit = 100) {
  const startAt = Number(q.get('startAt') ?? 0)
  const maxResults = Math.min(limit, Number(q.get('maxResults') ?? (limit === 100 ? 50 : limit)))
  if (![startAt, maxResults].every((x) => Number.isInteger(x) && x >= 0)) throw new ApiError(400, 'Invalid page.')
  return { startAt, maxResults, total: all.length, isLast: startAt + maxResults >= all.length, values: all.slice(startAt, startAt + maxResults) }
}

export function write<T>(state: State, change: (copy: State) => T) {
  admin(state)
  const copy = structuredClone(state)
  const result = change(copy)
  Object.assign(state, copy)
  return result
}

function status(s: State, input: S['StatusCreate'], id?: string) {
  check(input)
  const name = typeof input.name === 'string' ? input.name.trim() : ''
  const category = Object.hasOwn(categories, input.statusCategory) && categories[input.statusCategory]
  if (!name || [...name].length > 60 || /^\p{Nd}+$/u.test(name) || !category ||
      s.statuses.some((x) => x.id !== id && x.name.toLowerCase() === name.toLowerCase())) throw new ApiError(400, 'Invalid status.')
  const data = { name, category, description: input.description ?? '' }
  if (id !== undefined) {
    const old = lookup(s, id)
    if (!old) throw notFound('The status')
    return Object.assign(old, data)
  }
  const created = { id: String(s.nextId++), ...data }
  s.statuses.push(created)
  return created
}

function remap(s: State, p: string, next: Flow, mappings: S['StatusMigration'][], record: RecordChange, overrides: S['StatusMappingDTO'][] = [], assigning = false) {
  const keep = next.statuses.map((x) => x.statusReference)
  const old = columns(s, p).map((x) => x.id)
  const targets = new Map<string, string>()
  function add(kind: string, list: S['StatusMigration'][]) {
    for (const { oldStatusReference: from, newStatusReference: to } of list) {
      if (!old.includes(from) || keep.includes(from) || !keep.includes(to) || targets.has(kind + '/' + from)) throw new ApiError(400, 'Invalid mapping.')
      targets.set(kind + '/' + from, to)
    }
  }
  add('', mappings)
  for (const m of overrides) if (m.projectId === p) add(m.issueTypeId, m.statusMigrations)
  const missing = new Set<string>()
  for (const i of s.issues.filter((i) => i.projectId === p && (assigning || flowOf(s, p, i.typeId).id === next.id) && !keep.includes(i.statusId))) {
    const before = { ...i }
    const id = targets.get(i.typeId + '/' + i.statusId) ?? targets.get('/' + i.statusId)
    if (!id) {
      missing.add(lookup(s, i.statusId).name)
      continue
    }
    i.statusId = id
    if (categoryOf(s, id).key !== 'new') i.inBacklog = false
    i.updated = new Date().toISOString()
    record(s, i, before)
  }
  if (missing.size) throw new ApiError(400, 'Choose replacements for ' + [...missing].join(', ') + '.')
}

function check(input: object) {
  for (const [key, value] of Object.entries(input)) {
    if (key === 'scope' && (value?.type !== 'GLOBAL' || value.project)) throw new ApiError(400, 'Only GLOBAL scope is supported.')
    if (['rules', 'actions', 'triggers', 'screens', 'screen', 'conditions', 'validators', 'properties', 'transitionScreen', 'approvalConfiguration', 'customIssueEventId'].includes(key)
        && value != null && Object.keys(value).length) throw new ApiError(400, 'Unsupported field ' + key)
  }
}

export function save(s: State, body: S['WorkflowCreateRequest'] | S['WorkflowUpdateRequest'], create: boolean, record: RecordChange) {
  check(body)
  if (!body.workflows?.length || ('scope' in body && body.scope && (body.scope.type !== 'GLOBAL' || body.scope.project))) throw new ApiError(400, 'Send global workflows.')
  const refs = new Map<string, string>()
  for (const x of body.statuses ?? []) {
    const id = x.id ?? status(s, x).id
    if (!x.statusReference || refs.has(x.statusReference) || !lookup(s, id) || (lookup(s, x.statusReference) && id !== x.statusReference)) throw new ApiError(400, 'Invalid statusReference.')
    refs.set(x.statusReference, id)
  }
  const resolve = (ref = '') => refs.get(ref) ?? ref
  const seen = new Set<string>()
  const saved = body.workflows.map((input) => {
    check(input)
    const update = input as S['WorkflowUpdate']
    if (create && update.id) throw new ApiError(400, 'Supply a workflow name without an ID.')
    if (!create && seen.has(update.id)) throw new ApiError(400, 'Supply each workflow only once.')
    seen.add(update.id)
    const old = create ? undefined : flow(s, update.id)
    if (old && !update.version?.versionNumber) throw new ApiError(400, 'Supply versionNumber.')
    if (old && (old.version.versionNumber !== update.version.versionNumber || (update.version.id && update.version.id !== old.id))) throw new ApiError(409, 'Reload the workflow.')
    const id = old?.id ?? randomUUID()
    const name = old?.name ?? (input as S['WorkflowCreate']).name?.trim()
    if (!name || [...name].length > 255 || s.workflows.some((f) => f.id !== id && f.name.toLowerCase() === name.toLowerCase())) throw new ApiError(400, 'Choose a unique name.')
    const ids = (input.statuses ?? []).map((x) => { check(x); return resolve(x.statusReference) })
    if (ids.some((x) => !lookup(s, x)) || new Set(ids).size !== ids.length) throw new ApiError(400, 'Invalid statuses.')
    const used = new Set<string>()
    const transitions = (input.transitions ?? []).map(({ conditions: group, actions: sentActions, transitionScreen: sent, ...t }) => {
      const rule = sent === undefined ? old?.transitions.find(m => m.id === t.id)?.transitionScreen : sent
      const screenId = rule?.parameters?.screenId
      if (rule != null && (t.type === 'INITIAL' || (rule.id != null && (typeof rule.id !== 'string' || rule.id.includes('\0'))) || rule.ruleKey !== 'system:transition-screen' ||
        Object.keys(rule).some(k => !['ruleKey', 'parameters', 'id'].includes(k)) || Object.keys(rule.parameters ?? {}).length !== 1 ||
        !s.screens.screens.some(screen => screen.id === screenId))) throw new ApiError(400, 'Invalid transition screen.')
      const transitionScreen = rule && screenId ? { ...rule, parameters: { screenId } } : undefined
      check(t)
      const conditions = condition(s, group)
      if (conditions && t.type === 'INITIAL') throw new ApiError(400, 'The initial transition can’t have conditions.')
      const target = resolve(t.toStatusReference)
      const links = (t.links ?? []).map((l) => ({ fromStatusReference: resolve(l?.fromStatusReference ?? '') }))
      if (!t.id || !/^(0|[1-9]\d*)$/.test(t.id) || used.has(t.id) || !t.name?.trim() || [...t.name.trim()].length > 255 || !ids.includes(target) ||
          !t.type || !['INITIAL', 'GLOBAL', 'DIRECTED'].includes(t.type) || (t.type === 'DIRECTED') !== !!links.length ||
          new Set(links.map((l) => l.fromStatusReference)).size !== links.length || links.some((l) => !ids.includes(l.fromStatusReference))) throw new ApiError(400, 'Invalid transition.')
      used.add(t.id)
      return { id: t.id, name: t.name.trim(), type: t.type, links, toStatusReference: target, description: t.description, conditions, actions: parseActions(s, t.name.trim(), sentActions), transitionScreen }
    })
    if (transitions.filter((t) => t.type === 'INITIAL').length !== 1) throw new ApiError(400, 'Choose one initial transition.')
    const reached = new Set<string>()
    for (const _ of ids) for (const t of transitions) {
      if (t.type !== 'DIRECTED' || t.links.some((l) => reached.has(l.fromStatusReference))) reached.add(t.toStatusReference)
    }
    for (const x of ids) if (!reached.has(x)) throw new ApiError(400, 'Unreachable status: ' + lookup(s, x).name)
    const next = { id, name, description: input.description ?? '', version: { id, versionNumber: (old?.version.versionNumber ?? 0) + 1 },
      statuses: ids.map((statusReference) => ({ statusReference })), transitions }
    if (old) {
      const normalize = (m: S['StatusMigration']) => ({ oldStatusReference: resolve(m.oldStatusReference), newStatusReference: resolve(m.newStatusReference) })
      const overrides = (update.statusMappings ?? []).map((m) => ({ ...m, statusMigrations: m.statusMigrations.map(normalize) }))
      for (const m of overrides) {
        if (!s.projects.some((p) => p.id === m.projectId && flowOf(s, p.id, m.issueTypeId) === old)) throw notFound('The project')
        if (!s.types.some((t) => t.id === m.issueTypeId)) throw new ApiError(400, 'Choose an issue type.')
      }
      for (const p of s.projects) if (uses(s, p.id, old)) remap(s, p.id, next, (update.defaultStatusMappings ?? []).map(normalize), record, overrides)
      Object.assign(old, next)
    } else s.workflows.push(next)
    snapshot(s, next)
    return next
  })
  return details(s, saved)
}

export function changeStatuses(s: State, list: S['StatusUpdate'][], record: RecordChange) {
  if (!list?.length || new Set(list.map((x) => x.id)).size !== list.length) throw new ApiError(400, 'Send distinct statuses.')
  for (const x of list) {
    if (!x.id) throw new ApiError(400, 'Supply an ID.')
    status(s, x, x.id)
    const { key } = categoryOf(s, x.id)
    for (const i of s.issues.filter((i) => i.statusId === x.id && ((i.inBacklog && key !== 'new') || (key === 'done') !== !!i.resolutionId))) {
      const before = { ...i }
      if (key !== 'new') i.inBacklog = false
      i.updated = new Date().toISOString()
      record(s, i, before)
    }
  }
  return undefined
}

type Operations = 'getProjectWorkflow' | 'getWorkflowProjects' | 'setProjectWorkflow' | 'createStatuses' | 'updateStatuses' | 'deleteStatusesById' | 'getStatusesById' |
  'saveStatuses' | 'renameWorkflow' | 'search' | 'searchWorkflows' | 'readWorkflows' | 'createWorkflows' | 'updateWorkflows' | 'deleteInactiveWorkflow'

export function workflowHandlers(project: (s: State, key: unknown) => { id: string }, record: RecordChange): Pick<Handlers, Operations> {
  function ids(q: URLSearchParams) {
    const out = q.getAll('id').flatMap((v) => v.split(','))
    if (!out.length || out.includes('')) throw new ApiError(400, 'Supply status IDs.')
    return out
  }
  return {
    getProjectWorkflow: ({ state, params }) => {
      const p = project(state, params.projectIdOrKey).id
      const f = flowOf(state, p)
      return { ...assignment(state, p), workflowId: f.id, workflowName: f.name }
    },
    getWorkflowProjects: ({ state }) => {
      if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only server administrators can do this.')
      return state.projects.filter((p) => can(state, 'BROWSE_PROJECTS', p.id)).map((p) => ({ ...assignment(state, p.id), key: p.key, name: p.name, workflowId: flowOf(state, p.id).id }))
    },
    setProjectWorkflow: ({ state, params, body }) => {
      const p = project(state, params.projectIdOrKey).id
      return write(state, (s) => {
        if (body.seenWorkflowId != null && body.seenWorkflowId !== flowOf(s, p).id) throw new ApiError(409, 'The workflow changed.')
        if ((body.seenSchemeId || Object.keys(schemeOf(s, p).types).length) && body.seenSchemeId !== schemeOf(s, p).id) throw new ApiError(409, 'Reload the scheme.')
        const next = flow(s, body.workflowId)
        const overrides = (body.mappingsByIssueTypeOverride ?? []).map(m => ({ projectId: p, issueTypeId: m.issueTypeId!,
          statusMigrations: (m.statusMappings ?? []).map(x => ({ oldStatusReference: x.oldStatusId!, newStatusReference: x.newStatusId! })) }))
        remap(s, p, next, body.statusMappings ?? [], record, overrides, true)
        let scheme = s.workflowSchemes.find(x => x.automatic && x.flow === next.id)
        if (!scheme) {
          let name = next.name
          for (let n = 1; s.workflowSchemes.some(x => x.name.toLowerCase() === name.toLowerCase()); n++) name = next.name + ' (' + n + ')'
          scheme = { id: String(Math.max(...s.workflowSchemes.map(x => Number(x.id))) + 1), name, description: '', automatic: true, version: 1, flow: next.id, types: {} }
          s.workflowSchemes.push(scheme)
        }
        s.assignedSchemes.set(p, scheme.id)
        return undefined
      })
    },
    createStatuses: ({ state, body }) => write(state, (s) => {
      check(body)
      if (body.scope?.type !== 'GLOBAL' || body.scope.project || !body.statuses?.length) throw new ApiError(400, 'Send global statuses.')
      return body.statuses.map((x) => present(status(s, x)))
    }),
    updateStatuses: ({ state, body }) => write(state, (s) => {
      check(body)
      return changeStatuses(s, body.statuses, record)
    }),
    saveStatuses: ({ state, body }) => write(state, (s) => {
      for (const { id, seen } of body.statuses) {
        if (!seen?.statusCategory) throw new ApiError(400, 'Send each status as you saw it.')
        const old = lookup(s, id)
        if (!old) throw notFound('The status')
        const now = present(old)
        if (seen.name !== now.name || seen.description !== now.description || seen.statusCategory !== now.statusCategory) throw new ApiError(409, 'A status changed.')
      }
      return changeStatuses(s, body.statuses, record)
    }),
    renameWorkflow: ({ state, params, body }) => write(state, (s) => {
      const f = flow(s, params.id!)
      const name = body.name.trim()
      if (!name || [...name].length > 255) throw new ApiError(400, '', { name: 'Use 1 to 255 characters.' })
      if (!body.version) throw new ApiError(400, '', { version: 'Send the version that you read.' })
      if (body.version !== f.version.versionNumber) throw new ApiError(409, 'The workflow changed.')
      if (s.workflows.some((x) => x !== f && x.name.toLowerCase() === name.toLowerCase())) throw new ApiError(400, '', { name: 'Another workflow uses this name.' })
      f.name = name
      f.version.versionNumber++
      snapshot(s, f)
      const draft = s.drafts.get(f.id)
      if (draft?.baseVersion === body.version) draft.baseVersion++
      return { name, version: f.version.versionNumber }
    }),
    deleteStatusesById: ({ state, query }) => write(state, (s) => {
      for (const id of ids(query)) {
        if (!lookup(s, id)) throw notFound('The status')
        if (s.workflows.some((f) => f.statuses.some((x) => x.statusReference === id))) throw new ApiError(409, 'Status in use.')
        s.statuses = s.statuses.filter((x) => x.id !== id)
      }
      return undefined
    }),
    getStatusesById: ({ state, query }) => ids(query).map((id) => lookup(state, id)).filter(Boolean).map(present),
    search: ({ state, query: q }) => {
      const selected = q.has('projectId') ? columns(state, project(state, q.get('projectId')).id) : state.statuses
      const all = q.get('includeGlobalStatuses') === 'true' ? state.statuses : selected
      return page(q, all.map(present).filter((x) => x.name.toLowerCase().includes(q.get('searchString')?.toLowerCase() ?? '') &&
        (!q.has('statusCategory') || x.statusCategory === q.get('statusCategory'))), 200)
    },
    searchWorkflows: ({ state, query: q }) => {
      admin(state)
      const selected = q.has('projectId') ? project(state, q.get('projectId')).id : undefined
      if (q.has('scope') && q.get('scope') !== 'GLOBAL') throw new ApiError(400, 'Only GLOBAL scope is supported.')
      const all = state.workflows.filter((f) => (!selected || uses(state, selected, f)) && f.name.toLowerCase().includes(q.get('queryString')?.toLowerCase() ?? '') &&
        (!q.has('isActive') || String(state.projects.some((p) => uses(state, p.id, f))) === q.get('isActive'))).sort((a, b) => a.name.localeCompare(b.name))
      if (!['', 'name', '+name', 'name ASC', '-name', 'name DESC'].includes(q.get('orderBy') ?? '')) throw new ApiError(400, 'Order by name.')
      if (['-name', 'name DESC'].includes(q.get('orderBy') ?? '')) all.reverse()
      const result = page(q, all)
      const data = details(state, result.values)
      return { ...result, values: data.workflows, statuses: data.statuses }
    },
    readWorkflows: ({ state, body }) => {
      admin(state)
      const requested = (body.projectAndIssueTypes ?? []).map((x) => flowOf(state, project(state, x.projectId).id, x.issueTypeId).id).concat(body.workflowIds ?? [])
      return details(state, state.workflows.filter((f) => (!requested.length && !body.workflowNames?.length) || requested.includes(f.id) || body.workflowNames?.includes(f.name)))
    },
    createWorkflows: ({ state, body }) => write(state, (s) => save(s, body, true, record)),
    updateWorkflows: ({ state, body }) => write(state, (s) => save(s, body, false, record)),
    deleteInactiveWorkflow: ({ state: s, params }) => {
      admin(s)
      const f = flow(s, params.entityId!)
      if (f.id === defaultFlow || s.projects.some(p => uses(s, p.id, f)) || s.workflowSchemes.some(x => !x.automatic && (x.flow === f.id || Object.values(x.types).includes(f.id)))) throw new ApiError(409, 'Workflow in use.')
      s.workflowSchemes = s.workflowSchemes.filter(x => x.flow !== f.id)
      s.workflows = s.workflows.filter((w) => w !== f)
      s.workflowHistory.delete(f.id)
      s.drafts.delete(f.id)
      return undefined
    },
  }
}
