import { requiredByList } from './fieldSchemes.ts'
import type { Handlers } from './handlers.ts'
import type { components } from '../src/api/schema'
import { componentsOf } from './components.ts'
import { versionFields, versionsOf } from './versions.ts'
import { contextFor } from './contexts.ts'
import { categoryOf, type Doc, type MockIssue, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { can } from './permissions.ts'

type S = components['schemas']
const builtins = ['description', 'assignee', 'priority', 'labels', 'components', 'versions', 'fixVersions', 'duedate', 'reporter', 'timetracking']
/** Only moves use these. */
const forMoves = ['comment', 'resolution']
export const visibleField = (key: string) => ({ key, create: true, edit: true, page: true, required: false })
type Catalogue = Pick<S['ScreenCatalogue'], 'screens' | 'version'> & {
  schemes: (S['ScreenSchemeDetails'] & { id: number; automatic?: boolean })[]
  groups: (S['IssueTypeScreenSchemeDetails'] & { id: string; automatic?: boolean })[]
  projects: Record<string, string>
  descriptions: Record<string, string>
}
export function initialScreens(): Catalogue {
  return {
    schemes: [{ id: 1, name: 'Default', screens: { default: 1 } }],
    groups: [{ id: '1', name: 'Default', issueTypeMappings: [{ issueTypeId: 'default', screenSchemeId: '1' }] }],
    projects: {}, descriptions: {},
    version: 1, screens: [{ id: '1', tabs: [{ id: 1, name: 'Main' }], name: 'Default', fields: builtins.map(visibleField) }] }
}

function active(state: State, key: string) {
  return builtins.includes(key) || forMoves.includes(key) || state.fields.some(f => f.id === key && !f.trashed)
}

function assignments(state: State, projectId: string): S['ScreenAssignment'][] {
  const data = state.screens
  const schemeId = data.projects[projectId] ?? '1'
  const group = data.groups.find(g => g.id === schemeId)!
  return group.issueTypeMappings.map(m => {
    const screens = data.schemes.find(s => String(s.id) === m.screenSchemeId)!.screens
    return { projectId, schemeId, issueTypeId: m.issueTypeId === 'default' ? '' : m.issueTypeId, id: String(screens.default),
      create: screens.create?.toString(), edit: screens.edit?.toString(), view: screens.view?.toString() }
  })
}

export function catalogue(state: State) {
  return {
    version: state.screens.version,
    screens: state.screens.screens.map(s => ({ ...s, fields: s.fields.filter(f => active(state, f.key)) })),
    assignments: state.projects.filter(p => can(state, 'BROWSE_PROJECTS', p.id)).flatMap(p => assignments(state, p.id)).filter(a => a.schemeId !== '1' || a.id !== '1' || a.issueTypeId || a.create || a.edit || a.view),
  }
}

export function changeScreens(state: State, body: S['ScreenChange']) {
  const data = state.screens
  if (!body || !Number.isInteger(body.version) || body.version < 1 || body.version > 2147483647 ||
    !['create', 'update', 'delete', 'assign'].includes(body.action) || (body.name != null && typeof body.name !== 'string') ||
    (body.action !== 'create' && typeof body.id !== 'string') ||
    (body.action === 'assign' && (typeof body.projectId !== 'string' || typeof body.issueTypeId !== 'string'))) throw new ApiError(400, 'Invalid screen change.')
  if (data.version !== body.version) throw new ApiError(409, 'Reload the screens.')
  const { id, action, projectId, issueTypeId } = body
  const old = data.screens.find(s => s.id === id)
  if (action !== 'create' && !old && !(action === 'assign' && id === '')) throw notFound('The screen')
  switch (action) {
    case 'assign':
      if (!state.projects.some(p => p.id === projectId && can(state, 'BROWSE_PROJECTS', p.id))) throw notFound('The project')
      if (body.overrides && Object.values(body.overrides).some(id => id && !data.screens.some(s => s.id === id))) throw new ApiError(400, 'Unknown screen.')
      if (issueTypeId !== '' && !state.types.some(t => t.id === issueTypeId)) throw new ApiError(400, 'Unknown issue type.')
      {
        let group = data.groups.find(g => g.id === (data.projects[projectId!] ?? '1'))!
        if (!body.shared && !group.automatic) {
          group = structuredClone(group)
          group.id = String(state.nextId++)
          group.name = 'Forms ' + group.id
          group.automatic = true
          data.groups.push(group)
          data.projects[projectId!] = group.id
        }
        const kind = issueTypeId || 'default'
        group.issueTypeMappings = group.issueTypeMappings.filter(m => m.issueTypeId !== kind)
        if (id) {
          const screens: S['ScreenTypes'] = { default: Number(id) }
          for (const op of ['create', 'edit', 'view'] as const) if (body.overrides?.[op]) screens[op] = Number(body.overrides[op])
          const scheme = { id: state.nextId++, automatic: true, name: 'Screen ' + id, screens }
          data.schemes.push(scheme)
          group.issueTypeMappings.push({ issueTypeId: kind, screenSchemeId: String(scheme.id) })
        } else if (!issueTypeId) group.issueTypeMappings.push({ issueTypeId: 'default', screenSchemeId: '1' })
        data.schemes = data.schemes.filter(s => !s.automatic || data.groups.some(g => g.issueTypeMappings.some(m => m.screenSchemeId === String(s.id))))
      }
      break
    case 'delete': {
      const used = state.workflows.filter(w => w.transitions.some(t => t.transitionScreen?.parameters.screenId === id))
      if (used.length) throw new ApiError(409, 'First remove the screen from these workflows: ' + used.map(w => w.name).sort().join(', ') + '.')
      const schemes = data.schemes.filter(s => Object.values(s.screens).includes(Number(id)))
      if (schemes.length) throw new ApiError(409, 'First remove the screen from these schemes: ' + schemes.map(s => s.name).join(', ') + '.')
      if (id === '1') throw new ApiError(409, 'This screen is in use.')
      data.screens = data.screens.filter(s => s.id !== id)
      break
    }
    case 'create':
    case 'update': {
      const previous = action === 'update' ? old : undefined
      const name = (body.name ?? previous?.name)?.trim()
      if (!name || [...name].length > 255 || name.includes('\0') || data.screens.some(s => s !== previous && s.name.toLowerCase() === name.toLowerCase())) {
        throw new ApiError(400, '', { name: 'Choose another name.' })
      }
      const fields = body.fields ?? previous?.fields
      if (!Array.isArray(fields)) throw new ApiError(400, 'Supply the fields.')
      if (body.fields) {
        if (fields.some(f => !f || !active(state, f.key) || [f.create, f.edit, f.page, f.required].some(flag => typeof flag !== 'boolean')) ||
          new Set(fields.map(f => f.key)).size !== fields.length) throw new ApiError(400, 'Invalid fields.')
        previous?.fields.forEach((f, i) => { if (!active(state, f.key)) fields.splice(i, 0, f) })
      }
      const source = body.tabs ?? previous?.tabs ?? [{ id: -1, name: 'Main' }]
      if (!source.length || new Set(source.map(t => t.id)).size !== source.length ||
        source.some(t => !t.name?.trim() || t.name.includes('\0') || [...t.name.trim()].length > 255 || !t.id || (t.id > 0 && !previous?.tabs?.some(old => old.id === t.id))) ||
        new Set(source.map(t => t.name.trim().toLowerCase())).size !== source.length) throw new ApiError(400, 'Invalid tabs.')
      const tabs = source.map(t => ({ name: t.name, id: t.id! < 0 ? state.nextId++ : t.id! }))
      for (const f of fields) f.tabId = String(tabs[Math.max(0, source.findIndex(t => String(t.id) === f.tabId))]!.id)
      if (previous) Object.assign(previous, { name, fields, tabs })
      else data.screens.push({ id: String(state.nextId++), name, fields, tabs })
      break
    }
    default: throw new ApiError(400, 'Unknown action.')
  }
  data.version++
}

export function screen(state: State, project: string, type: string, screenId?: string, mode: 'create' | 'edit' | 'view' = 'view') {
  const choices = assignments(state, project)
  const assigned = (scope: string) => {
    const a = choices.find(a => a.issueTypeId === scope)
    return a?.[mode] ?? a?.id
  }
  const versions = versionsOf(state, project)
  const isVersion = (key: string) => (versionFields as readonly string[]).includes(key)
  const id = screenId ?? assigned(type) ?? assigned('') ?? '1'
  const current = state.screens.screens.find(s => s.id === id)!
  const tabs = current.tabs!
  const ordered = tabs.flatMap(t => current.fields.filter(f => (f.tabId ?? String(tabs[0]!.id)) === String(t.id)).map(f => ({ ...f, tab: tabs.length > 1 ? t.name : '' })))
  return ordered.filter(f => active(state, f.key) && (screenId || !forMoves.includes(f.key)))
    .filter(f => f.key !== 'components' || componentsOf(state, project).length)
    .filter(f => !isVersion(f.key) || versions.length).map(f => isVersion(f.key) && versions.every(v => v.archived) ? { ...f, required: false } : f).filter(f => {
    const custom = state.fields.find(c => c.id === f.key)
    return !custom || contextFor(custom, project, type)
  }).map(f => {
    const custom = state.fields.find(c => c.id === f.key)
    return custom ? { ...f, required: f.required || requiredByList(state, project, type, f.key), kind: custom.kind, name: custom.name } : f
  })
}

function content(n: unknown): boolean {
  if (!n || typeof n !== 'object') return false
  const node = n as { type?: string; text?: string; content?: unknown[] }
  return node.type === 'mention' || (typeof node.text === 'string' && !!node.text.trim()) || (Array.isArray(node.content) && node.content.some(content))
}

export function checkScreen(state: State, issue: MockIssue, before: MockIssue, input: Record<string, unknown>, creating: boolean, screenId?: string, comment?: Doc) {
  const fields = screen(state, issue.projectId, creating ? issue.typeId : before.typeId, screenId, creating ? 'create' : 'edit').filter(f => creating ? f.create : f.edit)
  const allowed = new Set(fields.map(f => f.key))
  if (!screenId) allowed.add('summary').add('issuetype').add('security')
  if (creating) allowed.add('project')
  const errors: Record<string, string> = {}
  for (const key of Object.keys(input)) if (!allowed.has(key)) errors[key] = 'This field is not on the form.'
  for (const { key, required } of fields) {
    if (!required || (!creating && !screenId && !(key in input))) continue
    if (key === 'resolution' && categoryOf(state, issue.statusId).key !== 'done') continue
    if (key === 'reporter' && !state.admins.has(state.me)) continue
    const v = key === 'timetracking' ? issue.original ?? issue.remaining : key === 'comment' ? comment : key === 'assignee' ? issue.assignee : key === 'resolution' && !(key in input) ? before.resolutionId : creating && key.startsWith('customfield_') ? issue.custom?.[key]?.[0] : !screenId || key in input ? input[key] : key === 'priority' ? issue.priorityId
      : key.startsWith('customfield_') ? issue.custom?.[key]?.[0] : issue[key as keyof MockIssue]
    if (v == null || (typeof v === 'string' && !v.trim()) || (Array.isArray(v) && !v.length)
      || (typeof v === 'object' && 'type' in v && v.type === 'doc' && !content(v))) {
      errors[key] = 'Enter a value for this required field.'
    }
  }
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
}

type Request = { state: State; params: Record<string, string>; query: URLSearchParams }
export function screenOperations(admin: (state: State) => void, page: <T>(query: URLSearchParams, values: T[]) => { values: T[] }) {
  const invalid = () => new ApiError(400, 'Invalid screen settings.')
  function read(c: Request) {
    admin(c.state)
    const key = c.query.get('projectKey')
    if (key && !c.state.projects.some(p => (p.key === key || p.formerKeys?.includes(key)) && can(c.state, 'BROWSE_PROJECTS', p.id))) throw notFound('Project')
    return c.state.screens
  }
  function one(c: Request) {
    const s = read(c).screens.find(s => s.id === c.params.screenId)
    if (!s) throw notFound('Screen')
    return s
  }
  function tab(c: Request) {
    const t = one(c).tabs!.find(t => String(t.id) === c.params.tabId)
    if (!t) throw notFound('Tab')
    return t
  }
  function validateMappings(c: Request, mappings: S['IssueTypeScreenSchemeMapping'][]) {
    if (!mappings?.length || new Set(mappings.map(m => m.issueTypeId)).size !== mappings.length ||
      mappings.some(m => !c.state.screens.schemes.some(s => String(s.id) === m.screenSchemeId) ||
        (m.issueTypeId !== 'default' && !c.state.types.some(t => t.id === m.issueTypeId)))) throw invalid()
  }
  function group(c: Request) {
    const g = read(c).groups.find(g => g.id === c.params.issueTypeScreenSchemeId)
    if (!g) throw notFound('Scheme')
    return g
  }
  function scheme(c: Request) {
    const g = read(c).schemes.find(g => String(g.id) === c.params.screenSchemeId)
    if (!g) throw notFound('Scheme')
    return g
  }
  function describe(c: Request, s: S['IssueScreen']) {
    return { id: Number(s.id), name: s.name, description: c.state.screens.descriptions[s.id] ?? '' }
  }
  function field(c: Request, id: string) {
    return { id, name: c.state.fields.find(f => f.id === id)?.name ?? id }
  }
  function add(c: Request, key: string) {
    const s = one(c)
    if (!active(c.state, key) || s.fields.some(f => f.key === key)) throw invalid()
    s.fields.push({ ...visibleField(key), tabId: String(tab(c).id) })
    c.state.screens.version++
    return field(c, key)
  }
  function projects(c: Request) {
    const d = read(c)
    return c.state.projects.filter(p => can(c.state, 'BROWSE_PROJECTS', p.id)).map(p => ({ id: p.id, key: p.key, name: p.name, scheme: d.projects[p.id] ?? '1' }))
  }
  function list<T extends { id: string | number; name: string }>(c: Request, rows: T[]) {
    const ids = c.query.getAll('id')
    const match = c.query.get('queryString')?.toLowerCase() ?? ''
    const order = c.query.get('orderBy') ?? ''
    return page(c.query, rows.filter(r => (!ids.length || ids.includes(String(r.id))) && r.name.toLowerCase().includes(match))
      .sort((a, b) => (order.startsWith('-') ? -1 : 1) * (order.endsWith('name') ? a.name.localeCompare(b.name) : Number(a.id) - Number(b.id))))
  }
  function inTab(c: Request) {
    const id = String(tab(c).id)
    const s = one(c)
    return s.fields.filter(f => (f.tabId ?? String(s.tabs![0]!.id)) === id && active(c.state, f.key))
  }
  return {
    getScreens: c => list(c, read(c).screens.map(s => describe(c, s))),
    createScreen: c => {
      const d = read(c)
      changeScreens(c.state, { action: 'create', version: d.version, name: c.body.name, fields: [] })
      const s = d.screens.at(-1)!
      d.descriptions[s.id] = c.body.description ?? ''
      return describe(c, s)
    },
    updateScreen: c => {
      const s = one(c)
      changeScreens(c.state, { action: 'update', version: c.state.screens.version, name: c.body.name, id: s.id })
      if (c.body.description != null) c.state.screens.descriptions[s.id] = c.body.description
      return describe(c, s)
    },
    deleteScreen: c => {
      const s = one(c)
      if (c.state.screens.schemes.some(g => Object.values(g.screens).includes(Number(s.id)))) throw invalid()
      changeScreens(c.state, { action: 'delete', version: c.state.screens.version, id: s.id })
      return undefined
    },
    getScreensForField: c => page(c.query, catalogueAfterAdmin(c).filter(s => s.fields.some(f => f.key === c.params.fieldId)).map(s => {
      const id = s.fields.find(f => f.key === c.params.fieldId)?.tabId
      return { ...describe(c, s), tab: s.tabs?.find(t => !id || String(t.id) === id) }
    })),
    getBulkScreenTabs: c => {
      const screens = read(c).screens.filter(s => !c.query.has('screenId') || c.query.getAll('screenId').includes(s.id))
      const tabs = screens.map(s => ({ screenId: Number(s.id), tabs: s.tabs!.filter(t => !c.query.has('tabId') || c.query.getAll('tabId').includes(String(t.id))) }))
      const start = Number(c.query.get('startAt') ?? 0)
      return tabs.filter(s => s.tabs.length).slice(start, start + Math.min(100, Number(c.query.get('maxResult') ?? 100)))
    },
    getAllScreenTabs: c => one(c).tabs!,
    addScreenTab: c => {
      const s = one(c)
      if (!c.body.name?.trim() || c.body.name.includes('\0') || [...c.body.name].length > 255 || s.tabs!.some(t => t.name.toLowerCase() === c.body.name.toLowerCase())) throw invalid()
      const t = { id: c.state.nextId++, name: c.body.name }
      s.tabs!.push(t)
      c.state.screens.version++
      return t
    },
    renameScreenTab: c => {
      const t = tab(c)
      if (!c.body.name?.trim() || c.body.name.includes('\0') || [...c.body.name].length > 255 || one(c).tabs!.some(v => v !== t && v.name.toLowerCase() === c.body.name.toLowerCase())) throw invalid()
      t.name = c.body.name
      c.state.screens.version++
      return t
    },
    deleteScreenTab: c => {
      const s = one(c)
      const t = tab(c)
      if (s.tabs!.length === 1) throw invalid()
      s.tabs = s.tabs!.filter(v => v !== t)
      for (const f of s.fields) if (f.tabId === String(t.id)) f.tabId = String(s.tabs[0]!.id)
      c.state.screens.version++
      return undefined
    },
    moveScreenTab: c => {
      const s = one(c)
      const t = tab(c)
      const pos = Number(c.params.pos)
      if (!Number.isInteger(pos) || pos < 0 || pos >= s.tabs!.length) throw invalid()
      for (const f of s.fields) f.tabId ??= String(s.tabs![0]!.id)
      s.tabs!.splice(s.tabs!.indexOf(t), 1)
      s.tabs!.splice(pos, 0, t)
      c.state.screens.version++
      return undefined
    },
    getAvailableScreenFields: c => {
      const s = one(c)
      return [...builtins, ...forMoves, ...c.state.fields.filter(f => !f.trashed).map(f => f.id)].filter(k => !s.fields.some(f => f.key === k)).map(k => field(c, k))
    },
    getAllScreenTabFields: c => inTab(c).map(f => field(c, f.key)),
    addFieldToDefaultScreen: c => add({ ...c, params: { screenId: '1', tabId: String(read(c).screens[0]!.tabs![0]!.id) } }, c.params.fieldId!),
    addScreenTabField: c => add(c, c.body.fieldId),
    removeScreenTabField: c => {
      const f = inTab(c).find(f => f.key === c.params.id)
      if (!f) throw notFound('Field')
      one(c).fields = one(c).fields.filter(v => v !== f)
      c.state.screens.version++
      return undefined
    },
    moveScreenTabField: c => {
      const fields = inTab(c)
      const i = fields.findIndex(f => f.key === c.params.id)
      if (i < 0) throw notFound('Field')
      const [f] = fields.splice(i, 1)
      const to = c.body.position ? { First: 0, Last: fields.length, Earlier: Math.max(0, i - 1), Later: i + 1 }[c.body.position] : fields.findIndex(v => v.key === c.body.after?.split('/').at(-1)) + 1
      if (!c.body.position && !to) throw invalid()
      fields.splice(to, 0, f!)
      const s = one(c)
      s.fields = [...s.fields.filter(v => !fields.includes(v)), ...fields]
      c.state.screens.version++
      return undefined
    },
    getScreenSchemes: c => list(c, read(c).schemes.map(s => {
      if (!c.query.get('expand')?.includes('issueTypeScreenSchemes')) return s
      const values = c.state.screens.groups.filter(g => g.issueTypeMappings.some(m => m.screenSchemeId === String(s.id))).map(({ name, description, id }) => ({ name, description, id }))
      return { ...s, issueTypeScreenSchemes: { values, total: values.length, isLast: true } }
    })),
    createScreenScheme: c => {
      const d = read(c)
      if (Object.values(c.body.screens).some(id => !d.screens.some(s => Number(s.id) === id))) throw invalid()
      const id = c.state.nextId++
      d.schemes.push({ ...c.body, id })
      d.version++
      return { id }
    },
    updateScreenScheme: c => {
      const s = scheme(c)
      const screens = { ...s.screens }
      for (const [key, id] of Object.entries(c.body.screens ?? {})) {
        if (id === 'default' && key !== 'default') Reflect.deleteProperty(screens, key)
        else if (c.state.screens.screens.some(s => s.id === id)) Object.assign(screens, { [key]: Number(id) })
        else throw invalid()
      }
      Object.assign(s, c.body, { screens, automatic: false })
      c.state.screens.version++
      return undefined
    },
    deleteScreenScheme: c => {
      const s = scheme(c)
      const d = read(c)
      if (s.id === 1 || d.groups.some(g => g.issueTypeMappings.some(m => m.screenSchemeId === String(s.id)))) throw invalid()
      d.schemes = d.schemes.filter(v => v !== s)
      d.version++
      return undefined
    },
    getIssueTypeScreenSchemes: c => list(c, read(c).groups.map(({ id, name, description }) => ({ id, name, description }))),
    createIssueTypeScreenScheme: c => {
      const d = read(c)
      validateMappings(c, c.body.issueTypeMappings)
      if (!c.body.issueTypeMappings.some(m => m.issueTypeId === 'default')) throw invalid()
      const id = String(c.state.nextId++)
      d.groups.push({ ...c.body, id })
      d.version++
      return { id }
    },
    updateIssueTypeScreenScheme: c => {
      Object.assign(group(c), c.body)
      c.state.screens.version++
      return undefined
    },
    deleteIssueTypeScreenScheme: c => {
      const g = group(c)
      if (g.id === '1' || projects(c).some(p => p.scheme === g.id)) throw invalid()
      c.state.screens.groups = read(c).groups.filter(v => v !== g)
      c.state.screens.version++
      return undefined
    },
    getIssueTypeScreenSchemeMappings: c => page(c.query, read(c).groups.filter(g => !c.query.has('issueTypeScreenSchemeId') || c.query.getAll('issueTypeScreenSchemeId').includes(g.id)).flatMap(g => g.issueTypeMappings.map(m => ({ ...m, issueTypeScreenSchemeId: g.id })))),
    appendMappingsForIssueTypeScreenScheme: c => {
      const g = group(c)
      validateMappings(c, c.body.issueTypeMappings)
      if (c.body.issueTypeMappings.some(m => g.issueTypeMappings.some(v => v.issueTypeId === m.issueTypeId))) throw invalid()
      g.issueTypeMappings.push(...c.body.issueTypeMappings)
      c.state.screens.version++
      return undefined
    },
    removeMappingsFromIssueTypeScreenScheme: c => {
      const g = group(c)
      if (!c.body.issueTypeIds?.length || c.body.issueTypeIds.includes('default')) throw invalid()
      g.issueTypeMappings = g.issueTypeMappings.filter(m => !c.body.issueTypeIds!.includes(m.issueTypeId))
      c.state.screens.version++
      return undefined
    },
    updateDefaultScreenScheme: c => {
      const g = group(c)
      if (!read(c).schemes.some(s => String(s.id) === c.body.screenSchemeId)) throw invalid()
      g.issueTypeMappings.find(m => m.issueTypeId === 'default')!.screenSchemeId = c.body.screenSchemeId!
      c.state.screens.version++
      return undefined
    },
    getIssueTypeScreenSchemeProjectAssociations: c => page(c.query, read(c).groups.map(({ id, name, description }) => ({
      issueTypeScreenScheme: { id, name, description }, projectIds: projects(c).filter(p => p.scheme === id && c.query.getAll('projectId').includes(p.id)).map(p => p.id),
    })).filter(a => a.projectIds.length)),
    getProjectsForIssueTypeScreenScheme: c => {
      const scheme = group(c)
      const text = c.query.get('query')?.toLowerCase() ?? ''
      return page(c.query, projects(c).filter(p => p.scheme === scheme.id && (p.name + ' ' + p.key).toLowerCase().includes(text)).map(({ id, name, key }) => ({ id, name, key })))
    },
    assignIssueTypeScreenSchemeToProject: c => {
      const d = read(c)
      const id = c.body.issueTypeScreenSchemeId ?? '1'
      const p = projects(c).find(p => p.id === c.body.projectId)
      if (!p || !d.groups.some(g => g.id === id)) throw notFound('Scheme or project')
      d.groups.find(g => g.id === id)!.automatic = false
      d.projects[p.id] = id
      d.version++
      return undefined
    },
  } satisfies Partial<Handlers>

  function catalogueAfterAdmin(c: Request) {
    admin(c.state)
    return catalogue(c.state).screens
  }
}
