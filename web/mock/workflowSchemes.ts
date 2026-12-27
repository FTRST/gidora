import type { components } from '../src/api/schema'
import { categoryOf, defaultFlow, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { admin, flow, schemeOf, write, type RecordChange } from './workflows.ts'

type S = components['schemas']
type Scheme = State['workflowSchemes'][number]
type Operations = 'getAllWorkflowSchemes' | 'createWorkflowScheme' | 'getWorkflowSchemeProjectAssociations' | 'assignSchemeToProject' |
  'switchWorkflowSchemeForProject' | 'readWorkflowSchemes' | 'updateSchemes' | 'getRequiredWorkflowSchemeMappings' |
  'deleteWorkflowScheme' | 'getWorkflowScheme' | 'updateWorkflowScheme' | 'deleteDefaultWorkflow' | 'getDefaultWorkflow' |
  'updateDefaultWorkflow' | 'deleteWorkflowSchemeIssueType' | 'getWorkflowSchemeIssueType' | 'setWorkflowSchemeIssueType' |
  'deleteWorkflowMapping' | 'getWorkflow' | 'updateWorkflowMapping' | 'getProjectUsagesForWorkflowScheme'

function find(s: State, id?: string) {
  admin(s)
  const item = s.workflowSchemes.find(x => x.id === id)
  if (!item) throw notFound('The scheme')
  return item
}
function named(s: State, name?: string) {
  const item = s.workflows.find(x => x.name === name)
  if (!item) throw new ApiError(400, 'Choose a workflow.')
  return item.id
}
function legacy(s: State, x: Scheme) {
  return { id: Number(x.id), name: x.name, description: x.description, defaultWorkflow: flow(s, x.flow).name,
    issueTypeMappings: Object.fromEntries(Object.entries(x.types).map(([k, id]) => [k, flow(s, id).name])) }
}
const usages = (s: State, id: string) => s.projects.filter(p => schemeOf(s, p.id).id === id).map(p => p.id)
function edit(s: State, id: string | undefined, change: (x: Scheme, copy: State) => void) {
  return write(s, copy => {
    const x = find(copy, id)
    if (x.id === '1' || usages(copy, x.id).length) throw new ApiError(409, 'Use a versioned update.')
    change(x, copy)
    x.automatic = false
    x.version++
    return legacy(copy, x)
  })
}
function set(s: State, x: Scheme, body: S['WorkflowScheme']) {
  if (body.updateDraftIfNeeded) throw new ApiError(400, 'Drafts are unavailable.')
  x.name = (body.name ?? x.name).trim()
  if (!x.name || x.name.includes('\0') || s.workflowSchemes.some(y => y !== x && y.name.toLowerCase() === x.name.toLowerCase())) throw new ApiError(400, 'Choose a name.')
  x.description = body.description ?? x.description
  if (body.defaultWorkflow) x.flow = named(s, body.defaultWorkflow)
  if (body.issueTypeMappings) x.types = Object.fromEntries(Object.entries(body.issueTypeMappings).map(([k, name]) => [k, named(s, name)]))
}
function changeFlow(s: State, x: Scheme, body: S['WorkflowSchemeUpdateRequest'] | S['WorkflowSchemeUpdateRequiredMappingsRequest']) {
  x.flow = flow(s, body.defaultWorkflowId ?? x.flow).id
  if (body.workflowsForIssueTypes) x.types = Object.fromEntries(body.workflowsForIssueTypes.flatMap(g => g.issueTypeIds.map(k => [k, flow(s, g.workflowId).id])))
}
function mapping(s: State, x: Scheme, name: string) {
  const id = named(s, name)
  return { workflow: name, defaultMapping: x.flow === id, issueTypes: Object.keys(x.types).filter(k => x.types[k] === id) }
}
export function workflowSchemeHandlers(project: (s: State, key: unknown) => { id: string }, record: RecordChange): Pick<Handlers, Operations> {
  function migrate(s: State, x: Scheme, projects: string[], targets?: S['MappingsByIssueTypeOverride'][], preview = false) {
    const needs = new Map<string, Set<string>>()
    for (const i of s.issues.filter(i => projects.includes(i.projectId))) {
      const f = flow(s, x.types[i.typeId] ?? x.flow)
      if (f.statuses.some(v => v.statusReference === i.statusId)) continue
      if (preview) {
        if (!needs.has(i.typeId)) needs.set(i.typeId, new Set())
        needs.get(i.typeId)!.add(i.statusId)
        continue
      }
      const to = targets?.find(t => t.issueTypeId === i.typeId)?.statusMappings?.find(m => m.oldStatusId === i.statusId)?.newStatusId
      if (!to || !f.statuses.some(v => v.statusReference === to)) throw new ApiError(400, 'Choose replacements.')
      const before = { ...i }
      i.statusId = to
      if (categoryOf(s, to).key !== 'new') i.inBacklog = false
      record(s, i, before)
    }
    return { statusMappingsByIssueTypes: [...needs].map(([issueTypeId, ids]) => ({ issueTypeId, statusIds: [...ids] })) }
  }
  function assign(state: State, key?: string, id = '1', targets?: S['MappingsByIssueTypeOverride'][]) {
    const p = project(state, key).id
    return write(state, s => {
      migrate(s, find(s, id), [p], targets)
      s.assignedSchemes.set(p, id)
      return undefined
    })
  }
  return {
    getAllWorkflowSchemes: ({ state, query }) => {
      admin(state)
      const startAt = Number(query.get('startAt') ?? 0), maxResults = Number(query.get('maxResults') ?? 50)
      const total = state.workflowSchemes.length
      return { startAt, maxResults, total, isLast: startAt + maxResults >= total, values: state.workflowSchemes.slice(startAt, startAt + maxResults).map(x => legacy(state, x)) }
    },
    createWorkflowScheme: ({ state, body }) => write(state, s => {
      const x: Scheme = { automatic: false, id: String(Math.max(...s.workflowSchemes.map(v => Number(v.id))) + 1), name: '', description: '', flow: defaultFlow, types: {}, version: 1 }
      set(s, x, body)
      s.workflowSchemes.push(x)
      return legacy(s, x)
    }),
    getWorkflowScheme: ({ state, params }) => legacy(state, find(state, params.id)),
    updateWorkflowScheme: ({ state, params, body }) => edit(state, params.id, (x, copy) => set(copy, x, body)),
    deleteWorkflowScheme: ({ state, params }) => {
      edit(state, params.id, () => {})
      state.workflowSchemes = state.workflowSchemes.filter(x => x.id !== params.id)
      return undefined
    },
    getDefaultWorkflow: ({ state, params }) => ({ workflow: flow(state, find(state, params.id).flow).name }),
    updateDefaultWorkflow: ({ state, params, body }) => edit(state, params.id, x => { x.flow = named(state, body.workflow) }),
    deleteDefaultWorkflow: ({ state, params }) => edit(state, params.id, x => { x.flow = defaultFlow }),
    getWorkflowSchemeIssueType: ({ state, params }) => {
      const x = find(state, params.id)
      return { issueType: params.issueType!, workflow: flow(state, x.types[params.issueType!] ?? x.flow).name }
    },
    setWorkflowSchemeIssueType: ({ state, params, body }) => edit(state, params.id, x => { x.types[params.issueType!] = named(state, body.workflow) }),
    deleteWorkflowSchemeIssueType: ({ state, params }) => edit(state, params.id, x => { delete x.types[params.issueType!] }),
    getWorkflow: ({ state, params, query }) => mapping(state, find(state, params.id), query.get('workflowName')!),
    updateWorkflowMapping: ({ state, params, body, query }) => edit(state, params.id, x => {
      const name = query.get('workflowName') ?? body.workflow!
      for (const k of mapping(state, x, name).issueTypes) delete x.types[k]
      for (const k of body.issueTypes ?? []) x.types[k] = named(state, name)
      if (body.defaultMapping) x.flow = named(state, name)
    }),
    deleteWorkflowMapping: ({ state, params, query }) => {
      edit(state, params.id, x => {
        const m = mapping(state, x, query.get('workflowName')!)
        for (const k of m.issueTypes) delete x.types[k]
        if (m.defaultMapping) x.flow = defaultFlow
      })
      return undefined
    },
    getWorkflowSchemeProjectAssociations: ({ state, query }) => {
      admin(state)
      return { values: query.getAll('projectId').map(id => ({ projectIds: [id], workflowScheme: legacy(state, schemeOf(state, project(state, id).id)) })) }
    },
    getProjectUsagesForWorkflowScheme: ({ state, params }) => {
      const x = find(state, params.workflowSchemeId)
      return { workflowSchemeId: x.id, projects: { values: usages(state, x.id).map(id => ({ id })) } }
    },
    assignSchemeToProject: ({ state, body }) => assign(state, body.projectId, body.workflowSchemeId),
    switchWorkflowSchemeForProject: ({ state, body }) => assign(state, body.projectId, body.targetSchemeId, body.mappingsByIssueTypeOverride),
    readWorkflowSchemes: ({ state, body }) => {
      admin(state)
      function metadata(key: string) {
        const { id, name, version, description } = flow(state, key)
        return { id, name, version, description }
      }
      const ids = [...body.workflowSchemeIds ?? [], ...(body.projectIds ?? []).map(p => schemeOf(state, project(state, p).id).id)]
      return state.workflowSchemes.filter(x => !ids.length || ids.includes(x.id)).map(x => ({
        id: x.id, name: x.name, description: x.description, version: { id: x.id, versionNumber: x.version }, scope: { type: 'GLOBAL' },
        defaultWorkflow: metadata(x.flow), workflowsForIssueTypes: [...new Set(Object.values(x.types))].map(id => ({ workflow: metadata(id), issueTypeIds: Object.keys(x.types).filter(k => x.types[k] === id) })),
      }))
    },
    getRequiredWorkflowSchemeMappings: ({ state, body }) => {
      const x = structuredClone(find(state, body.id))
      changeFlow(state, x, body)
      return migrate(state, x, usages(state, x.id), [], true)
    },
    updateSchemes: ({ state, body }) => write(state, s => {
      const x = find(s, body.id)
      if (x.id === '1' || x.version !== body.version.versionNumber) throw new ApiError(409, 'Reload the scheme.')
      set(s, x, { name: body.name, description: body.description })
      changeFlow(s, x, body)
      migrate(s, x, usages(s, x.id), body.statusMappingsByIssueTypeOverride)
      x.automatic = false
      x.version++
      return undefined
    }),
  }
}
