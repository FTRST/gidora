import languages from '../src/locales/languages.json' with { type: 'json' }
import type { Handlers } from './handlers.ts'
import { isFound, rolesOf, visibleUsers, type State } from './data.ts'
import { operationPage, can, findProject, projectPermissionKeys, requireAccess } from './permissions.ts'
import { ApiError, notFound } from './errors.ts'
import { notificationHandlers } from './notifications.ts'
import { findGroup } from './groups.ts'

const bad = () => new ApiError(400, 'Check the request.')
export function activePeople(state: State, q?: URLSearchParams) {
  const name = q?.get('query')?.toLowerCase() ?? ''
  if (name.includes('\0')) throw bad()
  return visibleUsers(state).filter(u => u.active && (!q?.get('accountId') || q.get('accountId') === u.accountId) &&
    u.displayName.toLowerCase().includes(name)).sort((a, b) => a.displayName.localeCompare(b.displayName) || a.accountId.localeCompare(b.accountId))
}
function picker(state: State, q: URLSearchParams) {
  if (!q.has('query') || ['projectId', 'fieldId', 'issueTypeId'].some(k => q.has(k))) throw bad()
  const exclude = [...q.getAll('excludeAccountIds'), ...q.getAll('exclude')]
  const { total, values } = operationPage(q, activePeople(state, q).filter(u => !exclude.includes(u.accountId)))
  return { total, users: values.map(({ accountId, displayName }) => ({ accountId, displayName })) }
}
export function permissionKeys(values: string[]) {
  if (!values?.length || values.some(k => !projectPermissionKeys.includes(k))) throw bad()
  return values as Parameters<typeof can>[1][]
}
function language(q: URLSearchParams) {
  if (q.get('key') === 'autoWatch') return false
  if (q.get('key') !== 'jira.user.locale') throw bad()
  return true
}
export const peopleOperations = {
  getAllUsersDefault: ({ state, query, view }) => operationPage(query, activePeople(state), 1000).values.map(view.user),
  findUsersForPicker: ({ state, query }) => picker(state, query),
  findUsersAndGroups: ({ state, query }) => {
    const users = picker(state, query)
    const fold = (s: string) => query.get('caseInsensitive') === 'true' ? s.toLowerCase() : s
    const { total, values } = operationPage(query, state.groups.filter(g => fold(g.name).includes(fold(query.get('query')!))))
    return { users, groups: { total, groups: values.map(({ name, groupId }) => ({ name, groupId })) } }
  },
  findBulkAssignableUsers: ({ state, query, view }) => {
    const projects = query.get('projectKeys')?.split(',')
    if (!projects?.length || projects.length > 100 || !query.has('query') && !query.get('accountId')) throw bad()
    const ids = projects.map(k => findProject(state, k).id)
    return operationPage(query, activePeople(state, query).filter(u => ids.some(p => can(state, 'ASSIGNABLE_USER', p, u.accountId))).slice(0, 1000), 1000).values.map(view.user)
  },
  findUsersByQuery: ({ state, query, view }) => {
    const match = /^is (reporter|assignee) of (\S+)$/i.exec(query.get('query') ?? '')
    if (!match) throw bad()
    const { id } = findProject(state, match[2]!.toUpperCase())
    const ids = state.issues.filter(i => i.projectId === id && isFound(state, i)).map(i => match[1]!.toLowerCase() === 'reporter' ? i.reporter : i.assignee)
    return operationPage(query, activePeople(state).filter(u => ids.includes(u.accountId)).slice(0, 1000).map(view.user), 1000, 100)
  },
  getPermittedProjects: ({ state, body }) => {
    const need = permissionKeys(body.permissions)
    return { projects: state.projects.filter(p => need.every(k => can(state, k, p.id))).map(p => ({ id: Number(p.id), key: p.key })) }
  },
  getLocale: ({ state }) => ({ locale: state.languages.get(state.me) ?? 'en' }),
  getPreference: ({ state, query }) => query.get('key') === 'jira.user.timezone' ? notificationHandlers.getEmailSchedule({ state }).timeZone
    : language(query) ? state.languages.get(state.me) ?? 'en' : String(state.autoWatch.get(state.me) ?? true),
  setPreference: ({ state, query, body }) => {
    if (query.get('key') === 'jira.user.timezone') {
      notificationHandlers.setEmailSchedule({ state, body: { ...notificationHandlers.getEmailSchedule({ state }), timeZone: body } })
    } else if (language(query)) {
      if (!languages.some((l) => l.code === body)) throw bad()
      state.languages.set(state.me, body)
    } else {
      if (!['true', 'false'].includes(body)) throw bad()
      state.autoWatch.set(state.me, body === 'true')
    }
    return undefined
  },
  removePreference: ({ state, query }) => {
    if (query.get('key') === 'jira.user.timezone') notificationHandlers.setEmailSchedule({ state, body: { ...notificationHandlers.getEmailSchedule({ state }), timeZone: 'UTC' } })
    else if (language(query)) state.languages.delete(state.me)
    else state.autoWatch.delete(state.me)
    return undefined
  },
  getProjectRoleDetails: ({ state, params, query, view }) => {
    const { id } = findProject(state, params.projectIdOrKey)
    requireAccess(state, id)
    const roles = query.get('currentMember') === 'true' ? rolesOf(state, id, state.me) : state.roles
    return roles.map(r => {
      const { self, admin, name, description, default: selected } = view.role(id, r.id)
      return { id: r.id, self, admin, name, description, default: selected }
    })
  },
  setActors: ({ state, params, body, view }) => {
    const { id, leadAccountId } = findProject(state, params.projectIdOrKey)
    requireAccess(state, id)
    const role = Number(params.id)
    view.role(id, role)
    const a = body.categorisedActors
    if (!a || body.id !== undefined && body.id !== role || Object.keys(a).some(k => !['atlassian-user-role-actor', 'atlassian-group-role-actor', 'atlassian-group-role-actor-id'].includes(k) || !Array.isArray(a[k]))) throw bad()
    const users = a['atlassian-user-role-actor'] ?? []
    const groups = [...(a['atlassian-group-role-actor'] ?? []).map(v => findGroup(state, null, v)), ...(a['atlassian-group-role-actor-id'] ?? []).map(v => findGroup(state, v))]
    if (users.includes(leadAccountId) !== (role === 1)) throw bad()
    const directory = visibleUsers(state)
    if (new Set(users).size !== users.length || new Set(groups).size !== groups.length ||
      users.some(account => !directory.some(u => u.accountId === account) && !state.roles.some(r => state.roleMembers.has(id + '/' + r.id + '/' + account)))) throw notFound('The person')
    for (const key of state.roleMembers) if (key.startsWith(id + '/' + role + '/')) state.roleMembers.delete(key)
    for (const [key, value] of state.projectGroups) if (key.startsWith(id + '/') && value === role) state.projectGroups.delete(key)
    for (const account of users) {
      for (const r of state.roles) state.roleMembers.delete(id + '/' + r.id + '/' + account)
      state.roleMembers.add(id + '/' + role + '/' + account)
    }
    for (const g of groups) state.projectGroups.set(id + '/' + g.groupId, role)
    return can(state, 'BROWSE_PROJECTS', id) ? view.role(id, role) : { ...view.role(id, role), actors: [] }
  },
} satisfies Partial<Handlers>
