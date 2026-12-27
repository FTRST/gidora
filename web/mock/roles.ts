import { closeComments, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context, Handlers } from './handlers.ts'
import type { OperationId } from './contract.ts'
import { workflowsNaming } from './rules.ts'

type Role = State['roles'][number]
type Request = Pick<Context<OperationId>, 'state' | 'view' | 'params'>
function check(state: State) {
  if (!state.admins.has(state.me)) throw new ApiError(403, 'Only server administrators can manage roles.')
}
function find(c: Request) {
  check(c.state)
  const r = c.state.roles.find(r => r.id === Number(c.params.id))
  if (!r) throw notFound('The role')
  return r
}
function info(c: Request, r: Role) {
  return { id: r.id, name: r.name, description: r.description, admin: r.admin, default: r.default, self: `${c.view.api}/role/${r.id}` }
}
function memberships(state: State, id: number) {
  return [...state.roleMembers].filter(item => {
    const [project, role] = item.split('/')
    return Number(role) === id && state.projects.some(p => p.id === project)
  })
}
const holds = (g: { type: string; value?: string }, r: Role) => g.type === 'projectRole' && g.value === String(r.id)
const names = (l: State['notificationSchemes'][number]['lines'][number], r: Role) => l.kind === 'ProjectRole' && l.value === String(r.id)
function details(c: Request, r: Role) {
  return { ...info(c, r), version: r.version, schemes: c.state.schemes.filter(s => s.grants.some(g => holds(g, r))).length + c.state.security.filter(s => s.levels.some(l => l.members.some(g => holds(g, r)))).length + c.state.notificationSchemes.filter(s => s.lines.some(l => names(l, r))).length, members: memberships(c.state, r.id).length + [...c.state.projectGroups.values()].filter(id => id === r.id).length }
}
function change(c: Request, body: { name?: string; description?: string }, r?: Role, full = false) {
  check(c.state)
  const name = body?.name ?? (full ? undefined : r?.name)
  const description = body?.description ?? (full ? '' : r?.description ?? '')
  if (typeof name !== 'string' || !name.trim() || [...name.trim()].length > 80 || typeof description !== 'string') throw new ApiError(400, 'Check the role details.')
  if (c.state.roles.some(other => other !== r && other.name.toLowerCase() === name.trim().toLowerCase())) throw new ApiError(409, '', { name: 'Another role uses this name.' })
  if (!r) {
    r = { id: c.state.nextId++, name: '', description: '', version: 0, default: false, admin: false }
    c.state.roles.push(r)
  }
  r.name = name.trim()
  r.description = description
  r.version++
  return info(c, r)
}

export const roleHandlers = {
  getAllProjectRoles: c => c.state.roles.map(r => info(c, r)),
  getProjectRoleById: c => info(c, find(c)),
  createProjectRole: c => change(c, c.body),
  partialUpdateProjectRole: c => change(c, c.body, find(c)),
  fullyUpdateProjectRole: c => change(c, c.body, find(c), true),
  getRoleDetails: c => details(c, find(c)),
  setRoleDetails: c => {
    const r = find(c)
    if (!Number.isSafeInteger(c.body.version) || c.body.version < 1 || (c.body.default !== undefined && c.body.default !== true)) throw new ApiError(400, 'Check the role details.')
    if (c.body.version !== r.version) throw new ApiError(409, 'The role changed.')
    change(c, c.body, r)
    if (c.body.default) for (const other of c.state.roles) other.default = other === r
    return details(c, r)
  },
  deleteProjectRole: c => {
    const r = find(c)
    const swap = Number(c.query.get('swap'))
    const members = memberships(c.state, r.id)
    if (c.query.has('swap') && (!Number.isSafeInteger(swap) || swap <= 0 || swap === r.id || c.query.getAll('swap').length > 1)) throw new ApiError(400, 'Choose a replacement.')
    const flows = workflowsNaming(c.state, 'roleIds', String(r.id))
    if (flows.length && !r.admin && !r.default) throw new ApiError(409, `First remove the role from the moves of these workflows: ${flows.join(', ')}.`)
    if (r.admin || r.default || (!swap && (members.length || [...c.state.projectGroups.values()].includes(r.id)))) throw new ApiError(409, 'The role is in use.')
    if (swap && !c.state.roles.some(other => other.id === swap)) throw notFound('The role')
    for (const item of members) {
      c.state.roleMembers.delete(item)
      c.state.roleMembers.add(item.replace(`/${r.id}/`, `/${swap}/`))
    }
    for (const [key, id] of c.state.projectGroups) if (id === r.id) c.state.projectGroups.set(key, swap)
    for (const l of c.state.security.flatMap(s => s.levels)) l.members = l.members.filter(g => !holds(g, r))
    for (const s of c.state.schemes) s.grants = s.grants.filter(g => !holds(g, r))
    for (const s of c.state.notificationSchemes) s.lines = s.lines.filter(l => !names(l, r))
    closeComments(c.state, 'role', String(r.id))
    c.state.roles.splice(c.state.roles.indexOf(r), 1)
    return undefined
  },
} satisfies Partial<Handlers>
