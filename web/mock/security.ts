import type { Schemas } from '../src/api/client'
import { knownLevels, securityOf, type Level, type SecurityScheme, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { operationPage, can, findProject, requireAccess } from './permissions.ts'
import { check } from './schemes.ts'

function admin(state: State) {
  if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only administrators can change issue security.')
}
function readable(state: State) {
  return state.security.filter(s => can(state, 'ADMINISTER') || state.projects.some(p =>
    securityOf(state, p.id) === s && can(state, 'ADMINISTER_PROJECTS', p.id)))
}
function scheme(state: State, id: unknown) {
  const result = readable(state).find(s => s.id === Number(id))
  if (!result) throw notFound('The security scheme')
  return result
}
export function levelInfo(api: string, l: Level) {
  return { id: l.id, name: l.name, description: l.description, self: api + '/securitylevel/' + l.id }
}
function info(state: State, api: string, s: SecurityScheme) {
  const issueSecuritySchemeId = String(s.id)
  const levels = s.levels.map(l => ({ ...levelInfo(api, l), issueSecuritySchemeId, isDefault: l.isDefault }))
  const members = s.levels.flatMap(l => l.members.map(({ id, type, value }) => ({
    id: String(id), issueSecurityLevelId: l.id, issueSecuritySchemeId,
    holder: { type, value, parameter: type === 'group' ? state.groups.find(g => g.groupId === value)?.name : value },
  })))
  const def = levels.find(l => l.isDefault)
  return { ...s, levels, members, self: api + '/issuesecurityschemes/' + s.id, defaultSecurityLevelId: def && Number(def.id) }
}

type Change = Schemas['IssueSecurityChange']
function remap(state: State, old: Level[], next: Level[], mapping: Change['mapping'], project?: string) {
  const moves = old.flatMap(from => {
    if (next.some(l => l.id === from.id)) return []
    const issues = state.issues.filter(i => i.level === from.id && (!project || project === i.projectId))
    if (!issues.length) return []
    const id = mapping?.[from.id]
    if (!id) throw new ApiError(409, 'Choose a replacement for ' + issues.length + ' issues.')
    const to = next.find(l => l.id === id)
    if (!to && id !== 'none') throw new ApiError(400, 'Choose a replacement.')
    return [{ from, to, issues }]
  })
  for (const { from, to, issues } of moves) {
    for (const i of issues) {
      i.level = to?.id
      i.updated = new Date().toISOString()
      i.changes.push({ id: String(state.nextId++), created: i.updated, author: state.me,
        items: [{ field: 'security', fromId: from.id, from: from.name, toId: to?.id, to: to?.name ?? '' }] })
    }
  }
}
function save(state: State, body: Pick<Change, 'name' | 'description' | 'levels' | 'mapping'>, old?: SecurityScheme) {
  const name = (body.name ?? old?.name)?.trim()
  const bad = () => new ApiError(400, 'Check the scheme and its levels.')
  if (!name || [...name].length > 80 || state.security.some(s => s !== old && s.name.toLowerCase() === name.toLowerCase())) throw new ApiError(400, '', { name: 'Choose another name.' })
  const id = old?.id ?? state.nextId++
  const levels = body.levels?.map(l => {
    const saved = old?.levels.find(x => x.id === l.id)
    const name = (l.name ?? saved?.name)?.trim()
    if (!name || [...name].length > 80 || (l.id !== undefined && !saved)) throw bad()
    if (l.members?.some(m => m.type === 'userCustomField')) throw bad()
    const members = l.members?.map(holder => ({ ...check(state, { holder, permission: 'SET_ISSUE_SECURITY' }), id: state.nextId++ })) ?? saved?.members ?? []
    if (new Set(members.map(m => m.type + '/' + m.value)).size !== members.length) throw bad()
    return { id: saved?.id ?? String(state.nextId++), name, description: l.description ?? saved?.description ?? '',
      isDefault: l.isDefault ?? saved?.isDefault ?? false, members }
  }) ?? old?.levels ?? []
  if (new Set(levels.map(l => l.id)).size !== levels.length || new Set(levels.map(l => l.name.toLowerCase())).size !== levels.length || levels.filter(l => l.isDefault).length > 1) throw bad()
  if (old?.levels.some(l => l.isDefault && !levels.some(n => n.id === l.id))) throw new ApiError(409, 'Change the default first.')
  const result = { id, name, description: body.description ?? old?.description ?? '', version: (old?.version ?? 0) + 1, levels }
  if (old) {
    remap(state, old.levels, levels, body.mapping)
    Object.assign(old, result)
  } else state.security.push(result)
  return result
}

const bad = () => new ApiError(400, 'Check the scheme and levels.')
const includes = (q: URLSearchParams, key: string, id: string | number) => !q.has(key) || q.getAll(key).includes(String(id))
function editing(c: { state: State; params: Record<string, string>; query: URLSearchParams; body: unknown }) {
  admin(c.state)
  const s = scheme(c.state, c.params.schemeId ?? c.params.id)
  if (c.query.has('version') && c.query.get('version') !== String(s.version)) throw new ApiError(409, 'Reload issue security.')
  if (JSON.stringify(c.body)?.includes('\\u0000')) throw bad()
  return s
}
function level(s: SecurityScheme, id?: string) {
  const l = s.levels.find(l => l.id === id)
  if (!l) throw notFound('The level')
  return l
}

export const securityHandlers = {
  getSecurityLevels: ({ state, query, view }) => {
    admin(state)
    const all = state.security.flatMap(s => info(state, view.api, s).levels).filter(l => (
      !query.has('id') && !query.has('schemeId') || query.getAll('id').includes(l.id) || query.getAll('schemeId').includes(l.issueSecuritySchemeId)) && (query.get('onlyDefault') !== 'true' || l.isDefault))
    return operationPage(query, all)
  },
  getIssueSecurityLevelMembers: ({ state, query, params, view }) => {
    admin(state)
    const all = info(state, view.api, scheme(state, params.issueSecuritySchemeId)).members.filter(m => includes(query, 'issueSecurityLevelId', m.issueSecurityLevelId))
    return operationPage(query, all.map(m => ({ id: Number(m.id), issueSecurityLevelId: Number(m.issueSecurityLevelId), holder: m.holder })))
  },
  searchSecuritySchemes: ({ state, query, view }) => {
    admin(state)
    return operationPage(query, state.security.filter(s => includes(query, 'id', s.id)).flatMap(s => {
      const projectIds = state.projects.filter(p => securityOf(state, p.id) === s && includes(query, 'projectId', p.id)).map(p => Number(p.id))
      if (query.has('projectId') && !projectIds.length) return []
      const { id, name, description, self, defaultSecurityLevelId } = info(state, view.api, s)
      return [{ id, name, description, self, projectIds, defaultLevel: defaultSecurityLevelId }]
    }))
  },
  searchProjectsUsingSecuritySchemes: ({ state, query }) => {
    admin(state)
    return operationPage(query, state.projects.flatMap(p => {
      const s = securityOf(state, p.id)
      return s && includes(query, 'projectId', p.id) && includes(query, 'issueSecuritySchemeId', s.id) ? [{ projectId: p.id, issueSecuritySchemeId: String(s.id) }] : []
    }))
  },
  associateSchemesToProjects: ({ state, body }) => {
    admin(state)
    const p = findProject(state, body.projectId)
    requireAccess(state, p.id)
    const old = securityOf(state, p.id)
    if (body.schemeId === undefined) throw bad()
    const next = body.schemeId === null ? undefined : scheme(state, body.schemeId)
    const mapping: Record<string, string> = {}
    for (const m of body.oldToNewSecurityLevelMappings ?? []) {
      if (!old || old === next || !m.oldLevelId || m.oldLevelId in mapping || m.newLevelId === undefined || !old.levels.some(l => l.id === m.oldLevelId) ||
        m.newLevelId !== null && !next?.levels.some(l => l.id === m.newLevelId)) throw bad()
      mapping[m.oldLevelId] = m.newLevelId ?? 'none'
    }
    remap(state, old?.levels ?? [], next?.levels ?? [], mapping, p.id)
    state.projectSecurity.set(p.id, next?.id ?? 0)
    return undefined
  },
  setDefaultLevels: ({ state, body }) => {
    admin(state)
    const values = body.defaultValues
    if (!values?.length || values.length > 1000) throw bad()
    const changes = new Map<SecurityScheme, Level | undefined>()
    for (const v of values) {
      const s = scheme(state, v.issueSecuritySchemeId)
      if (changes.has(s) || v.defaultLevelId === undefined) throw bad()
      changes.set(s, v.defaultLevelId === null ? undefined : level(s, v.defaultLevelId))
    }
    for (const [s, chosen] of changes) {
      for (const l of s.levels) l.isDefault = l === chosen
      s.version++
    }
    return undefined
  },
  updateIssueSecurityScheme: c => {
    const s = editing(c)
    if (c.body.name === undefined && c.body.description === undefined) throw bad()
    save(c.state, c.body, s)
    return undefined
  },
  addSecurityLevel: c => {
    const s = editing(c)
    if (!c.body.levels?.length) throw bad()
    save(c.state, { levels: [...s.levels.map(({ id }) => ({ id })), ...c.body.levels] }, s)
    return undefined
  },
  updateSecurityLevel: c => {
    const s = editing(c)
    const target = level(s, c.params.levelId)
    if (c.body.name === undefined && c.body.description === undefined) throw bad()
    save(c.state, { levels: s.levels.map(l => l === target ? { id: l.id, name: c.body.name, description: c.body.description } : { id: l.id }) }, s)
    return undefined
  },
  removeLevel: c => {
    const s = editing(c)
    const target = level(s, c.params.levelId)
    const to = c.query.get('replaceWith')
    if (to !== null && !s.levels.some(l => l !== target && l.id === to)) throw bad()
    save(c.state, { levels: s.levels.filter(l => l !== target).map(({ id }) => ({ id })), mapping: to ? { [target.id]: to } : {} }, s)
    return undefined
  },
  addSecurityLevelMembers: c => {
    const s = editing(c)
    const target = level(s, c.params.levelId)
    if (!c.body.members?.length) throw bad()
    const added = c.body.members.map(holder => {
      if (holder.type === 'userCustomField') throw bad()
      return { ...check(c.state, { holder, permission: 'SET_ISSUE_SECURITY' }), id: c.state.nextId++ }
    })
    const all = [...target.members, ...added]
    if (new Set(all.map(m => m.type + '/' + m.value)).size !== all.length) throw bad()
    target.members = all
    s.version++
    return undefined
  },
  removeMemberFromSecurityLevel: c => {
    const s = editing(c)
    const target = level(s, c.params.levelId)
    const i = target.members.findIndex(m => String(m.id) === c.params.memberId)
    if (i < 0) throw notFound('The member')
    target.members.splice(i, 1)
    s.version++
    return undefined
  },
  getIssueSecuritySchemes: ({ state, view }) => ({ issueSecuritySchemes: readable(state).map(s => ({ ...info(state, view.api, s), members: undefined })) }),
  getIssueSecurityScheme: ({ state, view, params }) => info(state, view.api, scheme(state, params.id)),
  getProjectIssueSecurityScheme: ({ state, params, view }) => {
    const p = findProject(state, params.projectKeyOrId)
    requireAccess(state, p.id)
    return info(state, view.api, scheme(state, state.projectSecurity.get(p.id)))
  },
  getSecurityLevelsForProject: ({ state, view, params }) => ({
    levels: knownLevels(state, findProject(state, params.projectKeyOrId).id).map(l => ({ ...levelInfo(view.api, l), isDefault: l.isDefault })),
  }),
  getIssueSecurityLevel: ({ state, view, params }) => {
    const all = can(state, 'ADMINISTER') ? state.security.flatMap(s => s.levels) : state.projects.flatMap(p => knownLevels(state, p.id))
    const l = all.find(l => l.id === params.id)
    if (!l) throw notFound('The level')
    return { ...levelInfo(view.api, l), isDefault: l.isDefault }
  },
  getSecurityLevelMembers: ({ state, view, query }) => {
    const includes = (key: string, id: string) => !query.has(key) || query.getAll(key).includes(id)
    const all = readable(state).flatMap(s => info(state, view.api, s).members).filter(m =>
      includes('schemeId', m.issueSecuritySchemeId) && includes('levelId', m.issueSecurityLevelId) && includes('id', m.id))
    const startAt = Number(query.get('startAt') ?? 0)
    const maxResults = Math.min(100, Number(query.get('maxResults') ?? 50))
    return { startAt, maxResults, values: all.slice(startAt, startAt + maxResults), total: all.length, isLast: startAt + maxResults >= all.length }
  },
  createIssueSecurityScheme: ({ state, body }) => {
    admin(state)
    return { id: String(save(state, body).id) }
  },
  deleteSecurityScheme: ({ state, params }) => {
    admin(state)
    const s = scheme(state, params.schemeId)
    if (state.projects.some(p => securityOf(state, p.id) === s)) throw new ApiError(409, 'Scheme in use.')
    state.security.splice(state.security.indexOf(s), 1)
    return undefined
  },
  saveIssueSecurity: ({ state, body }) => {
    admin(state)
    const stale = new ApiError(409, 'Reload issue security.')
    if (body.project !== undefined) {
      const p = findProject(state, body.project)
      requireAccess(state, p.id)
      const old = securityOf(state, p.id)
      if ((old?.id ?? 0) !== body.previous || (old?.version ?? 0) !== body.version) throw stale
      const next = body.schemeId === 0 ? undefined : scheme(state, body.schemeId)
      if (body.targetVersion !== undefined && body.targetVersion !== (next?.version ?? 0)) throw stale
      remap(state, old?.levels ?? [], next?.levels ?? [], body.mapping, p.id)
      state.projectSecurity.set(p.id, body.schemeId)
    } else {
      const s = scheme(state, body.schemeId)
      if (body.version !== s.version) throw stale
      save(state, body, s)
    }
    return undefined
  },
} satisfies Partial<Handlers>
