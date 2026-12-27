import type { Handlers, Context } from './handlers.ts'
import { seesIssue, typesOf, type MockIssue, type State } from './data.ts'
import { contextFor } from './contexts.ts'
import { can } from './permissions.ts'
import { ApiError, notFound } from './errors.ts'

type Parameters = { isRequired?: boolean; description?: string; rendererType?: string }
type Item = { types: string[]; context: string }
type List = {
  id: number; name: string; description: string
  items: Map<string, Item>
  settings: Map<string, Map<number, Parameters>>
}
export type FieldLists = { lists: List[]; projects: Map<string, number> }
export const initialLists = (): FieldLists => ({
  lists: [{ id: 1, name: 'Default', description: '', items: new Map(), settings: new Map() }], projects: new Map(),
})
const bad = () => new ApiError(400, 'Check the field settings.')
const hidden = () => notFound('Field or project')
const scope = (s: State, p: string) => s.fieldLists.projects.get(p) ?? (s.fields.some(f => f.contexts.some(c => c.projects?.includes(p))) ? -Number(p) : 1)
function list(s: State, id: number) {
  const found = s.fieldLists.lists.find(l => l.id === id)
  if (!found) throw hidden()
  return found
}
function parameters(l: List, key: string, type: number, description?: string) {
  const values = l.settings.get(key)
  return { isRequired: ['summary', 'project', 'issuetype'].includes(key), description, ...values?.get(0), ...values?.get(type) }
}
export function requiredByList(s: State, p: string, type: string, key: string) {
  return parameters(list(s, s.fieldLists.projects.get(p) ?? 1), key, Number(type)).isRequired
}

type Read = Pick<Context<'getProjectFields'>, 'state' | 'params' | 'query' | 'view'>
export function fieldSchemes(admin: (s: State) => void, page: <T>(q: URLSearchParams, items: T[]) => { values: T[] },
  system: (c: Read) => string[], record: (s: State, i: MockIssue, old: MockIssue) => void, search: (s: State, q: string) => MockIssue[]) {
  const visible = (s: State) => s.projects.filter(p => can(s, 'BROWSE_PROJECTS', p.id))
  const projects = (s: State, q: URLSearchParams) => visible(s).filter(p => !q.has('projectId') || q.getAll('projectId').includes(p.id))
  function lists(s: State) {
    admin(s)
    return [...s.fieldLists.lists, ...visible(s).filter(p => scope(s, p.id) < 0).map(p =>
      ({ ...list(s, 1), name: p.name, description: '', id: -Number(p.id) }))]
  }
  function one(c: Read) {
    const l = lists(c.state).find(l => l.id === Number(c.params.id))
    if (!l) throw hidden()
    return l
  }
  function fields(c: Read, l: List) {
    const custom = c.state.fields.filter(f => !f.trashed).flatMap(f => {
      const types = l.id > 1 ? l.items.get(f.id)?.types : contextFor(f, l.id < 0 ? String(-l.id) : '')?.types
      return types && [{ key: f.id, types, description: f.description }] || []
    })
    return [...system(c).map(key => ({ key, types: [] as string[], description: undefined as string | undefined })), ...custom]
  }
  function describe(c: Read, l: List) {
    const { id, name, description } = l
    const path = c.view.api + '/config/fieldschemes/' + id
    return { id, name, description, isDefault: id === 1, fieldsCount: fields(c, l).length, links: { associations: path + '/fields', projects: path + '/projects' } }
  }
  function save(c: Read, body: { name?: string; description?: string }, create: boolean) {
    const s = c.state
    admin(s)
    const source = c.params.id ? one(c) : undefined
    if (source && source.id < 0) throw new ApiError(409)
    const name = (body.name ?? (create ? '' : source?.name))?.trim()
    const description = body.description ?? (create ? '' : source?.description ?? '')
    if (!name || [...name].length > 255 || (name + description).includes('\0') ||
      s.fieldLists.lists.some(l => (create || l !== source) && l.name.toLowerCase() === name.toLowerCase())) throw bad()
    const l = create ? { ...structuredClone(source ?? initialLists().lists[0]!), id: s.nextId++ } : source!
    if (create) {
      if (source?.id === 1) for (const f of s.fields) {
        const context = contextFor(f, '')
        if (context) l.items.set(f.id, { context: context.id, types: context.types })
      }
      s.fieldLists.lists.push(l)
    }
    Object.assign(l, { name, description })
    s.screens.version++
    const { links } = describe(c, l)
    return { id: l.id, name, description, links }
  }
  function field(s: State, key?: string) {
    if (!key?.startsWith('customfield_')) throw bad()
    const f = s.fields.find(f => f.id === key && !f.trashed)
    if (!f) throw hidden()
    return f
  }
  function change(s: State, fn: (copy: State) => void) {
    admin(s)
    const copy = { ...s, ...structuredClone({ fields: s.fields, fieldLists: s.fieldLists }) }
    fn(copy)
    s.fields = copy.fields
    s.fieldLists = copy.fieldLists
    s.screens.version++
    return { results: [] }
  }
  function set(s: State, id: number, key: string, types?: number[]) {
    const f = field(s, key)
    if (id < 0) throw new ApiError(409)
    const l = list(s, id)
    const general = f.contexts.find(c => !c.projects)
    if (!types) {
      if (id === 1 && general) Object.assign(general, { projects: [], detached: true })
      l.items.delete(key)
      l.settings.delete(key)
      return
    }
    if (types.some(t => !s.types.some(v => v.id === String(t))) || types.length !== new Set(types).size) throw bad()
    const c = general ?? f.contexts.find(c => c.detached)
    if (!c) throw new ApiError(409)
    if (id === 1) Object.assign(c, { projects: null, detached: false, types: types.map(String) })
    else l.items.set(key, { types: types.map(String), context: c.id })
  }
  function direct(c: Context<'createAssociations' | 'removeAssociations'>, remove: boolean) {
    const { fields, associationContexts } = c.body
    if (!fields?.length || fields.length > 50 || !associationContexts?.length || associationContexts.length > 100) throw bad()
    change(c.state, s => {
      for (const p of associationContexts) {
        if (p.type !== 'PROJECT_ID') throw bad()
        const project = visible(s).find(v => v.id === String(p.identifier))
        if (!project) throw hidden()
        if (project.archived) throw new ApiError(409)
        for (const f of fields) {
          if (f.type !== 'FIELD_ID') throw bad()
          set(s, scope(s, project.id), String(f.identifier), remove ? undefined : [])
        }
      }
    })
    return undefined
  }
  function readField(l: List, key: string, description?: string) {
    const workTypeParameters = [...l.settings.get(key)?.keys() ?? []].filter(Boolean).map(workTypeId =>
      ({ workTypeId, ...parameters(l, key, workTypeId, description) }))
    return { fieldId: key, parameters: parameters(l, key, 0, description), workTypeParameters }
  }
  return {
    getFieldAssociationSchemes: c => {
      const q = c.query.get('query')?.toLowerCase() ?? ''
      return page(c.query, lists(c.state).flatMap(l => {
        const projectIds = projects(c.state, c.query).filter(p => scope(c.state, p.id) === l.id).map(p => Number(p.id))
        if (c.query.has('projectId') && !projectIds.length || !(l.name + ' ' + l.description).toLowerCase().includes(q)) return []
        return [{ ...describe(c, l), matchedFilters: c.query.has('query') || c.query.has('projectId') ?
          { projectIds: c.query.has('projectId') ? projectIds : undefined, query: c.query.get('query') ?? undefined } : undefined }]
      }))
    },
    getFieldAssociationSchemeById: c => ({ ...describe(c, one(c)), id: c.params.id }),
    createFieldAssociationScheme: c => save(c, c.body, true),
    cloneFieldAssociationScheme: c => save(c, c.body, true),
    updateFieldAssociationScheme: c => save(c, c.body, false),
    deleteFieldAssociationScheme: c => {
      const l = one(c)
      if (l.id <= 1 || [...c.state.fieldLists.projects.values()].includes(l.id)) throw bad()
      c.state.fieldLists.lists.splice(c.state.fieldLists.lists.indexOf(l), 1)
      c.state.screens.version++
      return { deleted: true, id: String(l.id) }
    },
    searchFieldAssociationSchemeProjects: c => {
      const id = one(c).id
      return page(c.query, projects(c.state, c.query).filter(p => scope(c.state, p.id) === id &&
        [p.id, p.key, p.name].some(v => v.toLowerCase().includes(c.query.get('query')?.toLowerCase() ?? ''))).map(({ id, name, key }) => ({ id, name, key, deleted: false })))
    },
    getProjectsWithFieldSchemes: c => {
      admin(c.state)
      if (!c.query.has('projectId')) throw bad()
      return page(c.query, projects(c.state, c.query).map(p => ({ projectId: Number(p.id), schemeId: scope(c.state, p.id) })))
    },
    getFieldProjectAssociations: c => {
      admin(c.state)
      const f = field(c.state, c.params.fieldId)
      return page(c.query, visible(c.state).filter(p => typesOf(c.state, p.id).some(t => contextFor(f, p.id, t.id))).map(p => ({ projectId: p.id })))
    },
    getFieldAssociationSchemeItemParameters: c => {
      const l = one(c)
      const f = fields(c, l).find(f => f.key === c.params.fieldId)
      if (!f) throw hidden()
      return readField(l, f.key, f.description)
    },
    searchFieldAssociationSchemeFields: c => {
      const l = one(c)
      return page(c.query, fields(c, l).filter(f => !c.query.has('fieldId') || c.query.getAll('fieldId').includes(f.key)).map(f => {
        const p = readField(l, f.key, f.description)
        return { ...p, restrictedToWorkTypes: f.types, workTypeParameters: p.workTypeParameters.map(v => ({ ...v, workTypeId: String(v.workTypeId) })) }
      }))
    },
    getProjectFields: c => {
      const { state: s, query: q } = c
      if (!q.has('projectId') || !q.has('workTypeId') || q.get('maxResults') === '0') throw bad()
      const chosen = projects(s, q)
      if (chosen.length !== q.getAll('projectId').length) throw hidden()
      return page(q, chosen.flatMap(p => {
        const id = scope(s, p.id)
        const l = { ...list(s, Math.max(id, 1)), id }
        return typesOf(s, p.id).filter(t => q.getAll('workTypeId').includes(t.id)).flatMap(t => fields(c, l).filter(f =>
          (!q.has('fieldId') || q.getAll('fieldId').includes(f.key)) && (!f.types.length || f.types.includes(t.id))).map(f => ({
          projectId: Number(p.id), workTypeId: Number(t.id), fieldId: f.key, ...parameters(l, f.key, Number(t.id), f.description),
          ...(f.key === 'parent' && { isRequired: t.level === -1 }),
        })))
      }))
    },
    associateProjectsToFieldAssociationSchemes: c => change(c.state, s => {
      const seen = new Set<number>()
      for (const [id, v] of Object.entries(c.body)) {
        const l = list(s, Number(id))
        for (const n of v.projectIds) {
          const p = visible(s).find(p => Number(p.id) === n)
          if (!p) throw hidden()
          if (seen.has(n)) throw bad()
          if (scope(s, p.id) < 0 || p.archived) throw new ApiError(409)
          seen.add(n)
          if (l.id === 1) s.fieldLists.projects.delete(p.id)
          else s.fieldLists.projects.set(p.id, l.id)
        }
      }
      if (!seen.size) throw bad()
    }),
    createAssociations: c => direct(c, false),
    removeAssociations: c => direct(c, true),
    updateFieldsAssociatedWithSchemes: c => change(c.state, s => {
      if (!Object.keys(c.body).length || Object.keys(c.body).length > 100) throw bad()
      for (const [key, items] of Object.entries(c.body)) {
        if (!items?.length) throw bad()
        const seen = new Set<number>()
        for (const v of items) {
          if (!v.schemeIds?.length || v.schemeIds.length > 50) throw bad()
          for (const id of v.schemeIds) {
            if (seen.has(id)) throw bad()
            seen.add(id)
            set(s, id, key, v.restrictedToWorkTypes ?? [])
          }
        }
      }
    }),
    removeFieldsAssociatedWithSchemes: c => change(c.state, s => {
      if (!Object.keys(c.body).length || Object.keys(c.body).length > 100) throw bad()
      for (const [key, v] of Object.entries(c.body)) {
        if (!v.schemeIds?.length || v.schemeIds.length > 50 || new Set(v.schemeIds).size !== v.schemeIds.length) throw bad()
        for (const id of v.schemeIds) set(s, id, key)
      }
    }),
    updateFieldAssociationSchemeItemParameters: c => change(c.state, s => {
      if (!Object.keys(c.body).length || Object.keys(c.body).length > 100) throw bad()
      for (const [key, items] of Object.entries(c.body)) {
        if (!items.length || items.length > 50) throw bad()
        for (const v of items) {
          if (!v.schemeIds?.length || v.schemeIds.length > 50) throw bad()
          for (const id of v.schemeIds) {
            const l = list(s, id)
            const f = field(s, key)
            const item = id === 1 ? contextFor(f, '') : l.items.get(key)
            if (!item) throw hidden()
            if (!v.parameters && !v.workTypeParameters?.length) throw bad()
            const values = l.settings.get(key) ?? new Map<number, Parameters>()
            const update = (t: number, p: Parameters) => {
              if ((p.isRequired == null && p.description == null) || p.rendererType != null || p.description?.includes('\0') || t && !s.types.some(x => x.id === String(t))) throw bad()
              values.set(t, { ...values.get(t), ...p })
            }
            if (v.parameters) update(0, v.parameters)
            for (const { workTypeId, ...p } of v.workTypeParameters ?? []) {
              if (!workTypeId || item.types.length && !item.types.includes(String(workTypeId))) throw bad()
              update(workTypeId, p)
            }
            l.settings.set(key, values)
          }
        }
      }
    }),
    removeFieldAssociationSchemeItemParameters: c => {
      change(c.state, s => {
        let count = 0
        for (const [key, items] of Object.entries(c.body)) for (const v of items) {
          field(s, key)
          const values = list(s, v.schemeId!).settings.get(key)
          for (const t of v.workTypeIds ?? []) for (const k of v.parameters ?? []) {
            if (++count > 100 || !['description', 'isRequired'].includes(k)) throw bad()
            const entry = values?.get(t)
            if (entry) {
              Reflect.deleteProperty(entry, k)
              if (!Object.keys(entry).length) values?.delete(t)
            }
          }
        }
        if (!count) throw bad()
      })
      return undefined
    },
    replaceCustomFieldOption: ({ state: s, params, query, view }) => {
      admin(s)
      const f = field(s, params.fieldId)
      const old = params.optionId!
      const next = query.get('replaceWith')
      if (query.has('jql') && !query.get('jql')?.trim() || next === old) throw bad()
      const choices = f.options.filter(o => o.context === params.contextId)
      if (!choices.some(o => o.id === old) || next !== null && !choices.some(o => o.id === next && !o.disabled)) throw hidden()
      const issues = search(s, query.get('jql') ?? '').filter(i => !i.archived && !s.projects.find(p => p.id === i.projectId)?.archived && seesIssue(s, i) &&
        contextFor(f, i.projectId, i.typeId)?.id === params.contextId && i.custom?.[f.id]?.includes(old))
      if (issues.length > 100) throw bad()
      for (const i of issues) {
        const before = structuredClone(i)
        i.custom![f.id] = [...new Set(i.custom![f.id]!.map(x => x === old ? next : x).filter(x => x !== null))]
        record(s, i, before)
      }
      const now = Date.now()
      return { id: old, self: view.api + '/field/' + f.id + '/context/' + params.contextId + '/option/' + old + '/issue',
        status: 'COMPLETE', progress: 100, submitted: now, submittedBy: 0, lastUpdate: now, finished: now, elapsedRuntime: 0,
        result: { modifiedIssues: issues.map(i => Number(i.id)), unmodifiedIssues: [] } }
    },
  } satisfies Partial<Handlers>
}
