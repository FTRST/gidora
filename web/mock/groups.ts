import type { Handlers } from './handlers.ts'
import { closeComments, groupsOf, inGroup, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { can } from './permissions.ts'
import { workflowsNaming } from './rules.ts'

function check(state: State) {
  if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only an administrator can manage groups.')
}
function find(state: State, id?: string | null, name?: string | null) {
  if (!id && !name) throw new ApiError(400, 'Send groupId or groupname.')
  const g = state.groups.find((x) => (!id || x.groupId === id) && (!name || x.name === name))
  if (!g) throw notFound('The group')
  return g
}
function editable(state: State, query: URLSearchParams) {
  check(state)
  const g = find(state, query.get('groupId'), query.get('groupname'))
  if (g.builtIn) throw new ApiError(400, 'This group is built in and cannot be changed.')
  return g
}
const managed = (state: State, g: { groupId: string }) => state.signInSettings.groups.some((m) => m.groupId === g.groupId)
function byHand(state: State, query: URLSearchParams) {
  const g = editable(state, query)
  if (managed(state, g)) throw new ApiError(400, 'The identity provider manages this group. Change who is in it there.')
  return g
}
function named(state: State, value: unknown, self?: object) {
  const name = typeof value === 'string' ? value.trim() : ''
  if (!name || [...name].length > 255) throw new ApiError(400, '', { name: 'Use a name of 1 to 255 characters.' })
  if (state.groups.some((g) => g !== self && g.name.toLowerCase() === name.toLowerCase())) throw new ApiError(400, '', { name: 'Another group has this name.' })
  return name
}
const sorted = (state: State) => [...state.groups].sort((a, b) => a.name.localeCompare(b.name))

export const groupHandlers = {
  findGroups: ({ state, query }) => {
    const found = sorted(state).filter((g) => g.name.toLowerCase().includes((query.get('query') ?? '').toLowerCase()))
    return { total: found.length, groups: found.slice(0, 20).map((g) => ({ groupId: g.groupId, name: g.name })) }
  },
  createGroup: ({ state, view, body }) => {
    check(state)
    const g = { groupId: `group-${state.nextId++}`, name: named(state, body.name), builtIn: false, members: new Set<string>() }
    state.groups.push(g)
    return { ...view.group(g), self: `${view.api}/group?groupId=${g.groupId}` }
  },
  renameGroup: ({ state, params, body }) => {
    const g = editable(state, new URLSearchParams({ groupId: params.groupId! }))
    g.name = named(state, body.name, g)
    return undefined
  },
  removeGroup: ({ state, query }) => {
    const g = editable(state, query)
    const flows = workflowsNaming(state, 'groupIds', g.groupId)
    if (flows.length) throw new ApiError(409, `First remove the group from the moves of these workflows: ${flows.join(', ')}.`)
    state.groups.splice(state.groups.indexOf(g), 1)
    state.signInSettings.groups = state.signInSettings.groups.filter((m) => m.groupId !== g.groupId)
    for (const key of state.projectGroups.keys()) if (key.endsWith(`/${g.groupId}`)) state.projectGroups.delete(key)
    for (const l of state.security.flatMap(s => s.levels)) l.members = l.members.filter(x => x.value !== g.groupId)
    for (const s of state.schemes) s.grants = s.grants.filter((x) => x.value !== g.groupId)
    for (const s of state.notificationSchemes) s.lines = s.lines.filter((x) => x.value !== g.groupId)
    closeComments(state, 'group', g.groupId)
    return undefined
  },
  addUserToGroup: ({ state, view, query, body }) => {
    const g = byHand(state, query)
    if (!state.users.some((u) => u.accountId === body.accountId)) throw notFound('The person')
    g.members.add(body.accountId!)
    return view.group(g)
  },
  removeUserFromGroup: ({ state, query }) => {
    if (!byHand(state, query).members.delete(query.get('accountId') ?? '')) throw notFound('The person')
    return undefined
  },
  getUserGroups: ({ state, view, query }) => {
    const id = query.get('accountId')
    if (id !== state.me) check(state)
    if (!state.users.some((u) => u.accountId === id)) throw notFound('The person')
    return groupsOf(state, id!).map(view.group)
  },
  getManagedGroups: ({ state }) => {
    check(state)
    return sorted(state).map((g) => ({
      groupId: g.groupId, name: g.name, builtIn: g.builtIn, managed: managed(state, g),
      members: state.users.filter((u) => inGroup(state, g, u.accountId)).length,
      projects: [...state.projectGroups.keys()].filter((key) => key.endsWith(`/${g.groupId}`)).length,
      schemes: state.schemes.filter((s) => s.grants.some((x) => x.value === g.groupId)).length + state.security.filter(s => s.levels.some(l => l.members.some(x => x.value === g.groupId))).length + state.notificationSchemes.filter((s) => s.lines.some((x) => x.value === g.groupId)).length,
    }))
  },
} satisfies Partial<Handlers>
export { find as findGroup }
