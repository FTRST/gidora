import type { components } from '../src/api/schema'
import type { OperationId } from './contract.ts'
import { canWatch, groupsOf, rolesOf, visibleUsers, type MockFilter, type MockShare, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context, Handlers } from './handlers.ts'
import { parse } from './jql.ts'
import type { Views } from './views.ts'

type S = components['schemas']
type Any = Pick<Context<OperationId>, 'state' | 'params' | 'query' | 'view'>

const usual = ['issuetype', 'issuekey', 'summary', 'status', 'priority', 'assignee', 'updated']

/** The entries whose project, role and group still exist. */
export const sharesOf = (state: State, f: Pick<MockFilter, 'shares'>) => f.shares.filter((s) =>
  (!s.project || state.projects.some((p) => p.id === s.project) || state.trash.some((x) => x.project.id === s.project)) &&
  (!s.role || state.roles.some((r) => r.id === s.role)) && (!s.group || state.groups.some((g) => g.groupId === s.group)))

export function seesFilter(state: State, f: Pick<MockFilter, 'owner' | 'shares'>) {
  if (f.owner === state.me) return true
  if (!state.users.some((u) => u.accountId === f.owner && u.active)) return false
  return sharesOf(state, f).some((s) => s.group ? groupsOf(state, state.me).some((g) => g.groupId === s.group)
    : !s.project || state.projects.some((p) => p.id === s.project) && canWatch(state, s.project, state.me) && (!s.role || rolesOf(state, s.project, state.me).some((r) => r.id === s.role)))
}

/** Whether they can see everything that the query names. Only then others get it. */
export function readsQuery(state: State, f: MockFilter, id = state.me) {
  if (f.owner === id) return true
  try {
    if (f.jql) parse(f.jql, { ...state, me: id })
    return true
  } catch (error) {
    if (error instanceof ApiError) return false
    throw error
  }
}

export function share({ api, project, group }: Views, state: State, s: MockShare): S['SharePermission'] {
  const p = state.projects.find((x) => x.id === s.project && canWatch(state, x.id, state.me))
  if (s.group) return { id: s.id, type: 'group', group: group(state.groups.find((g) => g.groupId === s.group)!) }
  if (!s.project) return { id: s.id, type: 'loggedin' }
  if (!p) return { id: s.id, type: 'project-unknown' }
  const { self, id, key, name } = project(p)
  const r = state.roles.find((x) => x.id === s.role)
  return { id: s.id, type: 'project', project: { self, id, key, name }, ...(r && { role: { self: `${api}/project/${p.id}/role/${r.id}`, id: r.id, name: r.name, description: r.description } }) }
}

function present({ state, view }: Any, f: MockFilter): S['Filter'] {
  const own = f.owner === state.me, seen = seesFilter(state, f), star = f.stars.has(state.me)
  return {
    self: `${view.api}/filter/${f.id}`, id: f.id, name: f.name, viewUrl: `${new URL(view.api).origin}/search?filter=${f.id}`,
    ...(seen && { description: f.description }), ...(seen && readsQuery(state, f) && { jql: f.jql }),
    owner: view.user(state.users.find((u) => u.accountId === f.owner)!), favourite: star, favouritedCount: star ? 1 : 0,
    sharePermissions: sharesOf(state, f).map((s) => share(view, state, s)).filter((s) => own || !seen || s.type !== 'project-unknown'),
  }
}

function find({ state, params }: Any, status = 404) {
  const f = state.filters.find((x) => x.id === params.id)
  if (!f || !seesFilter(state, f)) throw status === 404 ? notFound('The filter') : new ApiError(status, 'Filter not found.')
  return f
}
function owned(c: Any, missing = 404, others = 403) {
  const f = find(c, missing)
  if (f.owner !== c.state.me) throw new ApiError(others, 'Only the owner of a filter can change it.')
  return f
}

const refuse = (message: string): never => { throw new ApiError(400, '', { sharePermissions: message }) }
type Entry = Omit<MockShare, 'id'>
export function resolve(state: State, p: S['SharePermissionInputBean']): Entry {
  if (p?.rights != null && p.rights !== 1) refuse('Others can only view a filter.')
  switch (p?.type as string) {
    case 'authenticated': case 'loggedin': return {}
    case 'group': {
      const g = state.groups.find((x) => p.groupId ? x.groupId === p.groupId : x.name === p.groupname)
      return g ? { group: g.groupId } : refuse('Choose an existing group.')
    }
    case 'project': case 'projectRole': {
      if (!state.projects.some((x) => x.id === p.projectId && canWatch(state, x.id, state.me))) refuse('Choose a project that you can see.')
      if (p.projectRoleId == null && p.type === 'project') return { project: p.projectId }
      const r = state.roles.find((x) => String(x.id) === p.projectRoleId)
      return r ? { project: p.projectId, role: r.id } : refuse('Choose an existing role.')
    }
  }
  return refuse('Use project, projectRole, group or authenticated.')
}
export const same = (a: Entry, b: Entry) => a.project === b.project && a.role === b.role && a.group === b.group
export const everyone = (s: Entry) => same(s, {})
export function replace(state: State, f: Pick<MockFilter, 'shares'>, wanted: Entry[]) {
  f.shares = wanted.filter((s, i) => wanted.findIndex((x) => same(x, s)) === i)
    .map((s) => f.shares.find((x) => same(x, s)) ?? { ...s, id: state.nextId++ })
}

function save(state: State, filter: MockFilter, body: S['Filter']) {
  if (!body || typeof body.name !== 'string' || (body.jql != null && typeof body.jql !== 'string') ||
      (body.description != null && typeof body.description !== 'string') || (body.favourite != null && typeof body.favourite !== 'boolean')) {
    throw new ApiError(400, 'Invalid filter.')
  }
  for (const key of ['editPermissions', 'sharedUsers', 'subscriptions']) {
    if (Object.hasOwn(body, key)) throw new ApiError(400, '', { [key]: 'This can’t be set.' })
  }
  const name = body.name?.trim()
  const own = state.filters.filter((f) => f.owner === state.me)
  if (!name || [...name].length > 255 || own.some((f) => f !== filter && f.name.toLowerCase() === name.toLowerCase())) {
    throw new ApiError(400, '', { name: 'Choose a different name.' })
  }
  if (!own.includes(filter) && own.length >= 500) throw new ApiError(400, '', { filter: 'Too many filters.' })
  if (body.jql != null) {
    try {
      parse(body.jql, state, false)
    } catch (error) {
      if (!(error instanceof ApiError)) throw error
      throw new ApiError(400, '', { jql: error.message })
    }
  }
  const shares = body.sharePermissions?.map((p) => resolve(state, {
    type: p.type as S['SharePermissionInputBean']['type'], projectId: p.project?.id, projectRoleId: p.role?.id == null ? undefined : String(p.role.id),
    groupId: p.group?.groupId ?? undefined, groupname: p.group?.name,
  }))
  if (shares && shares.length > 1 && shares.some(everyone)) refuse('Everyone who is signed in includes all others.')
  if (shares) replace(state, filter, shares)
  Object.assign(filter, { name, description: body.description ?? filter.description, jql: body.jql ?? filter.jql })
  if (body.favourite != null) filter.stars[body.favourite ? 'add' : 'delete'](state.me)
}

function searched({ state, query }: Any) {
  for (const field of ['startAt', 'maxResults', 'projectId']) {
    if (query.has(field) && !/^\d+$/.test(query.get(field)!)) throw new ApiError(400, 'Invalid page or project.')
  }
  const sort = query.get('orderBy') || 'name'
  const key = sort.trim().replace(/^[+-]/, '')
  const ids = query.getAll('id').flatMap((id) => id.split(','))
  const sub = query.get('isSubstringMatch') ?? 'false'
  if (!['name', 'id', 'owner', 'description', 'is_shared', 'is_favourite', 'favourite_count'].includes(key) ||
      !['true', 'false'].includes(sub) || ids.some((id) => !/^\d+$/.test(id))) throw new ApiError(400, 'Invalid filter search.')
  const name = query.get('filterName')?.toLowerCase()
  const owner = query.get('owner')?.toLowerCase(), account = query.get('accountId')
  const groupId = query.get('groupId'), groupName = query.get('groupname'), project = query.get('projectId')
  const all = query.get('overrideSharePermissions') === 'true' && state.admins.has(state.me)
  const value = (f: MockFilter) => key === 'id' ? Number(f.id) : key === 'name' || key === 'description' ? f[key].toLowerCase()
    : key === 'owner' ? f.owner : Number(key === 'is_shared' ? !!sharesOf(state, f).length : f.stars.has(state.me))
  return state.filters.filter((f) => {
    const shares = sharesOf(state, f)
    return (seesFilter(state, f) || all && !!shares.length) && (!ids.length || ids.includes(f.id)) &&
      (!name || (sub === 'true' ? f.name.toLowerCase().includes(name) : f.name.toLowerCase() === name)) &&
      (!account || f.owner === account) && (!owner || state.users.find((u) => u.accountId === f.owner)?.displayName.toLowerCase() === owner) &&
      (!groupId || shares.some((s) => s.group === groupId)) &&
      (!groupName || shares.some((s) => s.group && state.groups.find((g) => g.groupId === s.group)?.name === groupName)) &&
      (!project || canWatch(state, project, state.me) && shares.some((s) => s.project === project))
  }).sort((a, b) => {
    const x = value(a), y = value(b)
    return x === y ? Number(a.id) - Number(b.id) : (x < y ? -1 : 1) * (sort.trim().startsWith('-') ? -1 : 1)
  })
}
const byName = (a: MockFilter, b: MockFilter) => a.name.localeCompare(b.name)

export function filterHandlers(columnNames: (c: Pick<Any, 'state' | 'view'>) => Map<string, string>) {
  const label = (c: Any, ids: string[]) => {
    const names = columnNames(c)
    return ids.filter((id) => names.has(id)).map((id) => ({ label: names.get(id)!, value: id }))
  }
  function check(c: Any, columns: string[], unknown: number) {
    const names = columnNames(c)
    const wrong = (status: number) => new ApiError(status, '', { columns: 'Choose up to 10 different fields.' })
    if (!Array.isArray(columns) || new Set(columns).size !== columns.length || columns.filter((id) => id !== 'issuekey' && id !== 'summary').length > 10) throw wrong(400)
    if (columns.some((id) => !names.has(id))) throw wrong(unknown)
    return columns
  }
  return {
    createFilter: (c) => {
      const { state, body } = c
      const filter: MockFilter = { id: String(state.nextId++), name: '', description: '', jql: '', owner: state.me, stars: new Set(), shares: [] }
      save(state, filter, state.sharing.has(state.me) && !body.sharePermissions ? { ...body, sharePermissions: [{ type: 'loggedin' }] } : body)
      state.filters.push(filter)
      return present(c, filter)
    },
    getFilter: (c) => present(c, find(c)),
    updateFilter: (c) => {
      const filter = owned(c)
      save(c.state, filter, c.body)
      return present(c, filter)
    },
    deleteFilter: (c) => {
      const filter = owned(c)
      c.state.filters = c.state.filters.filter((f) => f !== filter)
      return undefined
    },
    getColumns: (c) => {
      const { columns } = find(c, 400)
      if (!columns) throw new ApiError(404, 'This filter has no columns of its own.')
      return label(c, columns)
    },
    setColumns: (c) => {
      const filter = owned(c, 400)
      filter.columns = check(c, c.body?.columns ?? [], 400)
      return {}
    },
    resetColumns: (c) => {
      delete owned(c, 400).columns
      return undefined
    },
    getMyFilters: (c) => c.state.filters.filter((f) => f.owner === c.state.me ||
      c.query.get('includeFavourites') === 'true' && f.stars.has(c.state.me) && seesFilter(c.state, f)).sort(byName).map((f) => present(c, f)),
    getFavouriteFilters: (c) => c.state.filters.filter((f) => f.stars.has(c.state.me) && seesFilter(c.state, f)).sort(byName).map((f) => present(c, f)),
    getFiltersPaginated: (c) => {
      const all = searched(c)
      const startAt = Number(c.query.get('startAt'))
      const maxResults = Math.min(100, Number(c.query.get('maxResults') ?? 50))
      const values = all.slice(startAt, startAt + maxResults).map((f) => {
        const { id, name, description, jql, owner, favourite, favouritedCount, sharePermissions, self, viewUrl } = present(c, f)
        return { id, name, description, jql, owner, favourite, favouritedCount, sharePermissions, self, viewUrl }
      })
      return { startAt, maxResults, values, total: all.length, isLast: startAt + values.length >= all.length }
    },
    setFavouriteForFilter: (c) => {
      const filter = find(c)
      filter.stars.add(c.state.me)
      return present(c, filter)
    },
    deleteFavouriteForFilter: (c) => {
      const filter = find(c)
      filter.stars.delete(c.state.me)
      return present(c, filter)
    },
    getSharePermissions: (c) => present(c, find(c)).sharePermissions!,
    getSharePermission: (c) => {
      const entry = present(c, find(c)).sharePermissions!.find((s) => String(s.id) === c.params.permissionId)
      if (!entry) throw notFound('The entry')
      return entry
    },
    addSharePermission: (c) => {
      const filter = owned(c, 404, 400)
      const added = resolve(c.state, c.body)
      if (!everyone(added) && filter.shares.some(everyone)) refuse('First stop sharing with everyone who is signed in.')
      replace(c.state, filter, everyone(added) ? [added] : [...filter.shares, added])
      return present(c, filter).sharePermissions!
    },
    deleteSharePermission: (c) => {
      const filter = owned(c, 404, 404)
      if (!filter.shares.some((s) => String(s.id) === c.params.permissionId)) throw notFound('The entry')
      filter.shares = filter.shares.filter((s) => String(s.id) !== c.params.permissionId)
      return undefined
    },
    changeFilterOwner: (c) => {
      const { state, params, body } = c
      const filter = state.filters.find((f) => f.id === params.id)
      const own = filter?.owner === state.me
      if (!filter || !own && !(state.admins.has(state.me) && sharesOf(state, filter).length)) {
        find(c)
        throw new ApiError(403, 'Only the owner of a filter can change it.')
      }
      const next = visibleUsers(state).find((u) => u.accountId === body.accountId && u.active)
      if (!next) throw notFound('The person')
      if (next.accountId === filter.owner) return undefined
      if (!own && !readsQuery(state, filter, next.accountId)) throw new ApiError(400, '', { accountId: 'The query names something that this person can’t see.' })
      const theirs = state.filters.filter((f) => f.owner === next.accountId)
      if (theirs.length >= 500) throw new ApiError(400, '', { filter: 'Too many filters.' })
      if (theirs.some((f) => f.name.toLowerCase() === filter.name.toLowerCase())) throw new ApiError(400, '', { name: 'This person has a filter with the same name.' })
      filter.owner = next.accountId
      return undefined
    },
    getDefaultShareScope: ({ state }) => ({ scope: state.sharing.has(state.me) ? 'AUTHENTICATED' : 'PRIVATE' }),
    setDefaultShareScope: ({ state, body }) => {
      if (!['GLOBAL', 'AUTHENTICATED', 'PRIVATE'].includes(body.scope)) throw new ApiError(400, '', { scope: 'Use AUTHENTICATED or PRIVATE.' })
      state.sharing[body.scope === 'PRIVATE' ? 'delete' : 'add'](state.me)
      return { scope: body.scope === 'PRIVATE' ? 'PRIVATE' : 'AUTHENTICATED' }
    },
    getIssueNavigatorDefaultColumns: (c) => label(c, c.state.usualColumns ?? usual),
    setIssueNavigatorDefaultColumns: (c) => {
      if (!c.state.admins.has(c.state.me)) throw new ApiError(403, 'Only server administrators can choose the usual columns.')
      const columns = check(c, (c.body as unknown as S['ColumnRequestBody'])?.columns ?? [], 404)
      c.state.usualColumns = columns.length ? columns : undefined
      return undefined
    },
  } satisfies Partial<Handlers>
}
