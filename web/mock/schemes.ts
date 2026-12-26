import { grantReasons, projectPermissions, visibleUsers, type Grant, type Scheme, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { importingWith } from './jira.ts'
import { can, findProject, projectPermissionKeys, requireAccess } from './permissions.ts'

type Views = { api: string }
type Sent = { permission?: string; holder?: { type: string; parameter?: string; value?: string } }
const bad = (message: string) => new ApiError(400, '', { permissions: message })
const onIssue = (key: string) => !['BROWSE_PROJECTS', 'ADMINISTER_PROJECTS', 'CREATE_ISSUES', 'SCHEDULE_ISSUES', 'MANAGE_SPRINTS_PERMISSION', 'ASSIGNABLE_USER'].includes(key)

function admin(state: State) {
  if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only server administrators can manage permission schemes.')
}
const inUse = (state: State, s: Scheme) => state.projects.filter((p) => state.projectSchemes.get(p.id) === s.id && can(state, 'BROWSE_PROJECTS', p.id))
/** People who manage a project see its scheme, and administrators all. */
const visible = (state: State) => state.schemes.filter((s) => can(state, 'ADMINISTER') || inUse(state, s).some((p) => can(state, 'ADMINISTER_PROJECTS', p.id)))
  .sort((a, b) => Number(b.id === state.defaultScheme) - Number(a.id === state.defaultScheme) || a.name.localeCompare(b.name))
function find(state: State, id: unknown, from = visible(state)) {
  const s = from.find((x) => x.id === Number(id))
  if (!s) throw notFound('The permission scheme')
  return s
}
function grantInfo(state: State, view: Views, s: Scheme, { id, permission, type, value }: Grant) {
  const parameter = type === 'group' ? state.groups.find((g) => g.groupId === value)?.name : value
  return { id, permission, self: `${view.api}/permissionscheme/${s.id}/permission/${id}`, holder: { type, ...(value && { parameter, value }) } }
}
function info(state: State, view: Views, s: Scheme, query: URLSearchParams) {
  return {
    id: s.id, name: s.name, description: s.description, version: s.version, default: s.id === state.defaultScheme, projects: inUse(state, s).length,
    self: `${view.api}/permissionscheme/${s.id}`, ...(query.get('expand') && { permissions: s.grants.map((g) => grantInfo(state, view, s, g)) }),
  }
}

export function check(state: State, { permission = '', holder }: Sent, existing?: Scheme): Omit<Grant, 'id'> {
  if (!projectPermissions.includes(permission)) throw bad('Choose a known project permission that can be granted.')
  const { type = '', parameter, value: sent } = holder ?? {}
  if (['projectLead', 'reporter', 'assignee'].includes(type)) {
    if (sent || parameter) throw bad('This kind of holder has no parameter or value.')
    if (type !== 'projectLead' && !onIssue(permission)) throw bad('The reporter and the assignee can only get permissions for existing issues.')
    return { permission, type }
  }
  if (type !== 'group' && sent && parameter && sent !== parameter) throw bad('The parameter and the value name different holders.')
  const value = sent || (type === 'group' ? state.groups.find((g) => g.name === parameter)?.groupId : parameter)
  if (type === 'userCustomField') {
    const field = state.fields.find(f => f.id === value || f.context === value)
    if (!field || !['userpicker', 'multiuserpicker'].includes(field.kind) || !onIssue(permission)) throw bad('Choose a people field and an issue permission.')
    const grant = { permission, type, value: field.id }
    if (field.trashed && !existing?.grants.some(g => same(g, grant))) throw bad('Choose an active people field.')
    return grant
  }
  const known = type === 'projectRole' ? state.roles.some((r) => String(r.id) === value)
    : type === 'group' ? state.groups.some((g) => g.groupId === value) : type === 'user' && state.users.some((u) => u.accountId === value)
  if (!known) throw bad('Choose an existing role, group or person.')
  return { permission, type, value }
}
const same = (a: Omit<Grant, 'id'>, b: Omit<Grant, 'id'>) => a.permission === b.permission && a.type === b.type && a.value === b.value

function replace(state: State, s: Scheme, sent: Sent[]) {
  const wanted = sent.map((g) => check(state, g, s))
  if (wanted.some((g, n) => wanted.findIndex((x) => same(x, g)) !== n)) throw bad('Send each grant only once.')
  for (const permission of projectPermissions) {
    const lead = { permission, type: 'projectRole', value: '1' }
    if (!wanted.some((g) => same(g, lead))) wanted.push(lead)
  }
  s.grants = wanted.map((g) => ({ ...g, id: s.grants.find((x) => same(x, g))?.id ?? state.nextId++ }))
}
function change(state: State, body: { name?: string; description?: string; version?: unknown; permissions?: Sent[] }, old?: Scheme) {
  const name = body.name?.trim() ?? ''
  if (!name || [...name].length > 80) throw new ApiError(400, '', { name: 'Enter a name of up to 80 characters.' })
  if (old && body.version !== undefined && body.version !== old.version) throw new ApiError(409, 'The permission scheme changed. Read it again.')
  if (state.schemes.some((s) => s !== old && s.name.toLowerCase() === name.toLowerCase())) throw new ApiError(409, '', { name: 'Another permission scheme uses this name.' })
  const s: Scheme = old ? { ...old } : { id: state.nextId++, name, description: '', version: 0, grants: [] }
  if (body.permissions || !old) replace(state, s, body.permissions ?? [])
  Object.assign(s, { name, description: body.description ?? s.description, version: s.version + 1 })
  if (old) state.schemes.splice(state.schemes.indexOf(old), 1, s)
  else state.schemes.push(s)
  return s
}
/** The project, for someone who may administer it. */
function administered(state: State, key: unknown) {
  const p = findProject(state, String(key).toUpperCase())
  requireAccess(state, p.id)
  return p
}

export const schemeHandlers = {
  setDefaultPermissionScheme: ({ state, params }) => {
    admin(state)
    state.defaultScheme = find(state, params.schemeId).id
    return undefined
  },
  getAllPermissionSchemes: ({ state, view, query }) => ({ permissionSchemes: visible(state).map((s) => info(state, view, s, query)) }),
  createPermissionScheme: ({ state, view, query, body }) => {
    admin(state)
    return info(state, view, change(state, body), query)
  },
  getPermissionScheme: ({ state, view, query, params }) => info(state, view, find(state, params.schemeId), query),
  updatePermissionScheme: ({ state, view, query, params, body }) => {
    admin(state)
    return info(state, view, change(state, body, find(state, params.schemeId)), query)
  },
  deletePermissionScheme: ({ state, params }) => {
    admin(state)
    const s = find(state, params.schemeId)
    const trash = state.trash.filter(x => state.projectSchemes.get(x.project.id) === s.id)
    if (trash.length) throw new ApiError(409, '', { trash: trash.map(x => x.project.key).sort().join(', ') })
    if (s.id === state.defaultScheme || importingWith(state) === s.id || inUse(state, s).length) throw new ApiError(409, 'The permission scheme is in use.')
    state.schemes.splice(state.schemes.indexOf(s), 1)
    return undefined
  },
  getPermissionSchemeGrants: ({ state, view, params }) => {
    const s = find(state, params.schemeId)
    return { permissions: s.grants.map((g) => grantInfo(state, view, s, g)) }
  },
  createPermissionGrant: ({ state, view, params, body }) => {
    admin(state)
    const s = find(state, params.schemeId)
    const g = { ...check(state, body), id: state.nextId++ }
    if (s.grants.some((x) => same(x, g))) throw new ApiError(400, 'The permission scheme has this grant already.')
    s.grants.push(g)
    s.version++
    return grantInfo(state, view, s, g)
  },
  getPermissionSchemeGrant: ({ state, view, params }) => {
    const s = find(state, params.schemeId)
    const g = s.grants.find((x) => x.id === Number(params.permissionId))
    if (!g) throw notFound('The permission grant')
    return grantInfo(state, view, s, g)
  },
  deletePermissionSchemeEntity: ({ state, params }) => {
    admin(state)
    const s = find(state, params.schemeId)
    const g = s.grants.find((x) => x.id === Number(params.permissionId))
    if (!g) throw new ApiError(400, 'The permission grant was not found.')
    if (g.type === 'projectRole' && g.value === '1') throw new ApiError(400, 'The role of the lead must keep every project permission.')
    s.grants.splice(s.grants.indexOf(g), 1)
    s.version++
    return undefined
  },
  getAssignedPermissionScheme: ({ state, view, query, params }) => {
    const p = administered(state, params.projectKeyOrId)
    return info(state, view, find(state, state.projectSchemes.get(p.id)), query)
  },
  assignPermissionScheme: ({ state, view, query, params, body }) => {
    const p = findProject(state, String(params.projectKeyOrId).toUpperCase())
    if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'You don’t have permission to make this change.')
    const s = find(state, body.id)
    state.projectSchemes.set(p.id, s.id)
    return info(state, view, s, query)
  },
  getProjectAccess: ({ state, query, params }) => {
    const id = query.get('accountId')
    if (!id) throw new ApiError(400, 'accountId is missing.')
    const p = administered(state, params.projectIdOrKey)
    const person = visibleUsers(state).find((u) => u.accountId === id)
    if (!person) throw notFound('The person')
    if (!person.active || !can(state, 'BROWSE_PROJECTS', p.id, id)) return { accountId: id, permissions: [] }
    const granted = grantReasons(state, p.id, id)
    const own = (state.schemes.find((s) => s.id === state.projectSchemes.get(p.id))?.grants ?? []).filter(g =>
      g.type === 'reporter' || g.type === 'assignee' || g.type === 'userCustomField' && state.fields.some(f => f.id === g.value && !f.trashed))
    const permissions = projectPermissionKeys.toSorted().map((permission) => ({
      permission,
      reasons: [
        ...(state.admins.has(id) && permission !== 'ASSIGNABLE_USER' ? [{ type: 'administrator' as const }] : []),
        ...granted.filter((r) => r.permission === permission).map(({ type, role, group }) => ({ type, ...(role && { role }), ...(group && { group }) })),
        ...own.filter((g) => g.permission === permission).map((g) => (g.type === 'userCustomField'
          ? { type: 'userCustomField' as const, field: state.fields.find(f => f.id === g.value)?.name }
          : { type: g.type as 'reporter' | 'assignee' })),
      ],
    }))
    return { accountId: id, permissions: permissions.filter((x) => x.reasons.length) }
  },
} satisfies Partial<Handlers>
