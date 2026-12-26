import type { Handlers } from './handlers.ts'
import type { State } from './data.ts'
import { roles } from './data.ts'
import { ApiError, notFound } from './errors.ts'

export function roleOf(state: State, project: string, id: string) {
  return roles.find((r) => state.roleMembers.has(`${project}/${r.id}/${id}`))
}

const names = {
  ADMINISTER: 'Manage the server',
  CREATE_PROJECT: 'Create projects',
  USER_PICKER: 'Search visible people',
  BROWSE_PROJECTS: 'Browse projects',
  CREATE_ISSUES: 'Create issues',
  EDIT_ISSUES: 'Edit issues',
  TRANSITION_ISSUES: 'Change issue status',
  SCHEDULE_ISSUES: 'Order issues and move them to or from the backlog',
  ASSIGN_ISSUES: 'Assign issues',
  ASSIGNABLE_USER: 'Be assigned issues',
  MODIFY_REPORTER: 'Change the reporter',
  DELETE_ISSUES: 'Delete issues',
  ADD_COMMENTS: 'Add comments',
  EDIT_OWN_COMMENTS: 'Edit own comments',
  DELETE_ALL_COMMENTS: 'Delete any comment',
  DELETE_OWN_COMMENTS: 'Delete own comments',
  ADMINISTER_PROJECTS: 'Manage projects',
}
type Permission = keyof typeof names
const global = (key: string) => ['ADMINISTER', 'CREATE_PROJECT', 'USER_PICKER'].includes(key)
const invalid = () => new ApiError(400, 'Choose known permissions and a valid context.')
function permission(key: string) {
  if (!Object.hasOwn(names, key)) throw invalid()
  return key as Permission
}

export function can(state: State, key: Permission, project = '', id = state.me) {
  const admin = state.admins.has(id)
  if (global(key)) return admin || key === 'USER_PICKER'
  const role = roleOf(state, project, id)?.id
  const member = role === 1 || role === 2
  switch (key) {
    case 'BROWSE_PROJECTS': return admin || !!role
    case 'ASSIGNABLE_USER': return member
    case 'MODIFY_REPORTER': return admin
    case 'ADMINISTER_PROJECTS':
    case 'DELETE_ALL_COMMENTS': return admin || role === 1
    default: return admin || member
  }
}

export function requireAccess(state: State, project: string, key: Permission = 'ADMINISTER_PROJECTS') {
  if (!can(state, 'BROWSE_PROJECTS', project)) throw notFound('The project')
  if (!can(state, key, project)) throw new ApiError(403, 'Your project role does not allow this change.')
}

function describe(key: Permission) {
  return { key, name: names[key], type: global(key) ? 'GLOBAL' as const : 'PROJECT' as const }
}

export const getAllPermissions: Handlers['getAllPermissions'] = () => ({
  permissions: Object.fromEntries(Object.keys(names).map(key => [key, describe(permission(key))])),
})

export function mine(state: State, query: URLSearchParams, project?: string) {
  const keys = query.has('permissions') ? query.getAll('permissions').flatMap(v => v.split(',')) : Object.keys(names)
  return { permissions: Object.fromEntries(keys.map(value => {
    const key = permission(value.trim())
    const havePermission = global(key) ? can(state, key) : project ? can(state, key, project)
      : state.projects.some(p => can(state, 'BROWSE_PROJECTS', p.id) && can(state, key, p.id))
    return [key, { ...describe(key), havePermission }]
  })) }
}

export const getBulkPermissions: Handlers['getBulkPermissions'] = ({ state, body }) => {
  if (!body || (body.projectPermissions && !Array.isArray(body.projectPermissions)) || (body.globalPermissions && !Array.isArray(body.globalPermissions))) throw invalid()
  const id = body.accountId ?? state.me
  if (id !== state.me && !can(state, 'ADMINISTER')) throw new ApiError(403, 'Only administrators can check another account.')
  if (!state.users.some(u => u.accountId === id && u.active)) throw notFound('The person')
  const globalPermissions = [...new Set(body.globalPermissions)].filter(key => {
    if (!global(key)) throw invalid()
    return can(state, permission(key), '', id)
  })
  let checks = body.globalPermissions?.length ?? 0
  const grants = new Map<string, { permission: string; projects: number[]; issues: number[] }>()
  for (const group of body.projectPermissions ?? []) {
    if (!group) throw invalid()
    const { permissions, projects = [], issues = [] } = group
    if (![permissions, projects, issues].every(Array.isArray)) throw invalid()
    checks += (projects.length + issues.length) * (permissions?.length ?? 0)
    if (!permissions?.length || !(projects.length + issues.length) || checks > 10000) throw invalid()
    for (const value of permissions) {
      const key = permission(value)
      if (global(key)) throw invalid()
      const grant = grants.get(key) ?? { permission: key, projects: [], issues: [] }
      function add(ids: number[], dest: number[], issue: boolean) {
        for (const n of ids) {
          if (!Number.isSafeInteger(n) || n <= 0) throw invalid()
          const project = issue ? state.issues.find(i => i.id === String(n))?.projectId : state.projects.find(p => p.id === String(n))?.id
          if (project && can(state, 'BROWSE_PROJECTS', project) && can(state, key, project, id) && !dest.includes(n)) dest.push(n)
        }
      }
      add(projects, grant.projects, false)
      add(issues, grant.issues, true)
      grants.set(key, grant)
    }
  }
  if (!checks || checks > 10000) throw invalid()
  return { globalPermissions, projectPermissions: [...grants.values()].filter(g => g.projects.length || g.issues.length) }
}
