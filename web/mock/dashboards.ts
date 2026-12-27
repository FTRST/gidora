import type { components } from '../src/api/schema'
import type { OperationId } from './contract.ts'
import { canWatch, visibleUsers, type MockDashboard, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { everyone, replace, resolve, same, seesFilter, share, sharesOf } from './filters.ts'
import type { Context, Handlers } from './handlers.ts'

type S = components['schemas']
type Any = Pick<Context<OperationId>, 'state' | 'params' | 'query' | 'view'>
type Gadget = S['DashboardGadget']
const modules = new Map([
  ['gidora:created-finished', 'Created and finished'], ['gidora:field-counts', 'Issues by field'],
  ['gidora:filter-results', 'Filter results'], ['gidora:my-issues', 'My open issues'],
  ['gidora:sprint-burndown', 'Sprint burndown'], ['gidora:status-history', 'Issues by status'],
  ['gidora:text', 'Text'], ['gidora:velocity', 'Velocity'],
])
const bad = (key: string): never => { throw new ApiError(400, '', { [key]: 'Invalid dashboard setting.' }) }
const forbidden = () => new ApiError(403, 'Only the owner can change this dashboard.')

function find({ state, params }: Any, write = false) {
  const d = state.dashboards.find((x) => x.id === (params.dashboardId ?? params.id))
  if (!d || !seesFilter(state, d)) throw notFound('Dashboard')
  if (write && d.owner !== state.me) throw forbidden()
  return d
}

function present({ state, view }: Any, d: MockDashboard): S['Dashboard'] {
  const own = d.owner === state.me, seen = seesFilter(state, d), star = seen && d.stars.has(state.me)
  const { accountId, displayName, active, self } = view.user(state.users.find((x) => x.accountId === d.owner)!)
  return {
    id: d.id, name: d.name, self: `${view.api}/dashboard/${d.id}`, owner: { accountId, displayName, active, self },
    ...(seen && { description: d.description }), isWritable: own, isFavourite: star, popularity: Number(star),
    systemDashboard: false, editPermissions: [],
    sharePermissions: sharesOf(state, d).map((s) => share(view, state, s)).filter((s) => own || !seen || s.type !== 'project-unknown'),
  }
}

/** The entries of each dashboard that come back with only their ID, because the owner lost sight of the project. They stay. */
function hiddenEntries(state: State, list: S['SharePermission'][] | null | undefined, old: MockDashboard[]) {
  const unknown = (Array.isArray(list) ? list : []).filter((x) => x?.type === 'project-unknown' && x.id != null).map((x) => x.id)
  return old.map((d) => sharesOf(state, d).filter((s) => unknown.includes(s.id)))
}

function permissions(state: State, p: S['PermissionDetails'], replaced?: MockDashboard[]) {
  if (!p || (p.editPermissions != null && (!Array.isArray(p.editPermissions) || p.editPermissions.length))) bad('editPermissions')
  const list = Array.isArray(p.sharePermissions) && replaced ? p.sharePermissions.filter((x) => x?.type !== 'project-unknown' || x.id == null) : p.sharePermissions ?? []
  if (!Array.isArray(list) || list.length > 50) bad('sharePermissions')
  if (list.some((x) => x?.role && x.role.id == null)) bad('sharePermissions')
  const entries = list.map((x) => resolve(state, {
    type: x?.type as S['SharePermissionInputBean']['type'], projectId: x?.project?.id,
    projectRoleId: x?.role?.id == null ? undefined : String(x.role.id), groupId: x?.group?.groupId ?? undefined, groupname: x?.group?.name,
  }))
  const kept = Math.max(0, ...hiddenEntries(state, p.sharePermissions, replaced ?? []).map((x) => x.length))
  if (entries.length + kept > 1 && entries.some(everyone) || entries.length + kept > 50) bad('sharePermissions')
  return entries
}

function checkNames(state: State, owner: string, names: string[], skip: MockDashboard[]) {
  const others = state.dashboards.filter((d) => d.owner === owner && !skip.includes(d))
  if (others.length + names.length > 500) bad('owner')
  const all = [...others.map((d) => d.name), ...names]
  if (new Set(all.map((n) => n.toLowerCase())).size !== all.length) bad('name')
}

function save(c: Context<'createDashboard' | 'copyDashboard' | 'updateDashboard'>, mode: 'new' | 'copy' | 'edit') {
  const { state, body, query } = c
  const source = mode === 'new' ? undefined : find(c, mode === 'edit')
  if (!body || typeof body.name !== 'string' || !body.name.trim() || [...body.name.trim()].length > 255) bad('name')
  if (query.has('extendAdminPermissions') && query.get('extendAdminPermissions') !== 'false') bad('extendAdminPermissions')
  const name = body.name.trim()
  const description = body.description ?? (mode === 'copy' ? source?.description : '') ?? ''
  if (typeof description !== 'string' || [...description].length > 10000) bad('description')
  const shares = permissions(state, body, mode === 'edit' ? [source!] : [])
  if (mode === 'copy' && shares.length) bad('sharePermissions')
  const existing = mode === 'edit' ? source : undefined
  checkNames(state, state.me, [name], existing ? [existing] : [])
  const d: MockDashboard = existing ?? {
    id: String(state.nextId++), owner: state.me, name, description, shares: [], stars: new Set(), gadgets: [], settings: new Map(),
  }
  if (mode === 'copy' && source) {
    for (const g of source.gadgets) {
      const id = state.nextId++
      d.gadgets.push({ ...structuredClone(g), id })
      d.settings.set(id, structuredClone(source.settings.get(g.id)!))
    }
  }
  const kept = existing ? hiddenEntries(state, body.sharePermissions, [existing])[0]! : []
  Object.assign(d, { name, description })
  replace(state, d, [...kept, ...shares])
  if (!existing) state.dashboards.push(d)
  return present(c, d)
}

function bulk({ state, body }: Context<'bulkEditDashboards'>): S['BulkEditShareableEntityResponse'] {
  const ids = body?.entityIds
  if (!Array.isArray(ids) || !ids.length || ids.length > 100 || new Set(ids).size !== ids.length || !ids.every(Number.isSafeInteger)) bad('entityIds')
  const { action, changeOwnerDetails: next, permissionDetails: p } = body
  const admin = action === 'changeOwner' && state.admins.has(state.me)
  const list = state.dashboards.filter((d) => ids.includes(Number(d.id)) && (seesFilter(state, d) || admin && sharesOf(state, d).length))
  if (list.length !== ids.length) throw notFound('Dashboard')
  if (!admin && list.some((d) => d.owner !== state.me)) throw forbidden()
  if (body.extendAdminPermissions) bad('extendAdminPermissions')
  if (action === 'changeOwner') {
    if (!next || !next.newOwner || next.autofixName || p) return bad('changeOwnerDetails')
    if (!visibleUsers(state).some((u) => u.active && u.accountId === next.newOwner)) throw notFound('Person')
    checkNames(state, next.newOwner, list.map((d) => d.name), list)
    for (const d of list) d.owner = next.newOwner
  } else {
    if (!['changePermission', 'addPermission', 'removePermission'].includes(action) || next || !p?.sharePermissions) return bad('permissionDetails')
    const replaced = action === 'changePermission' ? list : undefined
    const grants = permissions(state, p, replaced)
    const kept = hiddenEntries(state, p.sharePermissions, replaced ?? [])
    const updates = list.map((d, i) => {
      const current = sharesOf(state, d)
      if (action === 'removePermission') return current.filter((x) => !grants.some((g) => same(g, x)))
      if (action === 'changePermission') return [...kept[i]!, ...grants]
      if (grants.some(everyone)) return grants
      const all = [...current, ...grants].filter((x, i, a) => i === a.findIndex((y) => same(x, y)))
      if (all.length > 50 || all.length > 1 && all.some(everyone)) bad('sharePermissions')
      return all
    })
    list.forEach((d, i) => replace(state, d, updates[i]!))
  }
  return { action }
}

function page(c: Any, search: boolean) {
  const { query: q, state } = c
  for (const key of ['startAt', 'maxResults']) if (q.has(key) && !/^\d+$/.test(q.get(key)!)) bad(key)
  const startAt = Number(q.get('startAt')), maxResults = Math.min(100, Number(q.get('maxResults') ?? (search ? 50 : 20)))
  if (!search && startAt > 2147483647) bad('startAt')
  if (!['', 'true', 'false'].includes(q.get('overrideSharePermissions') ?? '')) bad('overrideSharePermissions')
  const all = search && state.admins.has(state.me) && q.get('overrideSharePermissions') === 'true'
  const filter = search ? '' : q.get('filter') || ''
  const status = search ? q.get('status') || 'active' : 'active'
  const sort = search ? (q.get('orderBy') || 'name').trim() : 'name'
  const order = sort.replace(/^[+-]/, '')
  if (!['', 'my', 'favourite'].includes(filter)) bad('filter')
  if (!['active', 'archived', 'deleted'].includes(status)) bad('status')
  if (!['name', 'owner', 'description', 'id', 'is_favorite', 'favorite_count'].includes(order) || all && order === 'description') bad('orderBy')
  const project = q.get('projectId'), group = q.get('groupId'), groupName = q.get('groupname')
  if (search && project != null && !/^[1-9]\d*$/.test(project)) bad('projectId')
  const value = (x: MockDashboard) => order === 'id' ? Number(x.id) : order === 'owner' ? x.owner :
    order === 'name' || order === 'description' ? x[order].toLowerCase() : Number(seesFilter(state, x) && x.stars.has(state.me))
  const found = state.dashboards.filter((d) => {
    const shares = sharesOf(state, d)
    if (!seesFilter(state, d) && !(all && shares.length)) return false
    if (!search) return !filter || (filter === 'my' ? d.owner === state.me : d.stars.has(state.me))
    return status === 'active' && d.name.toLowerCase().includes(q.get('dashboardName')?.toLowerCase() ?? '') &&
      (!q.get('accountId') || d.owner === q.get('accountId')) &&
      (!q.get('owner') || state.users.find((x) => x.accountId === d.owner)?.displayName.toLowerCase() === q.get('owner')!.toLowerCase()) &&
      (!project || state.projects.some((p) => p.id === project) && canWatch(state, project, state.me) && shares.some((s) => s.project === project)) &&
      (!group || shares.some((s) => s.group === group)) &&
      (!groupName || shares.some((s) => state.groups.some((g) => g.groupId === s.group && g.name === groupName)))
  }).sort((a, b) => {
    const x = value(a), y = value(b)
    return x === y ? Number(a.id) - Number(b.id) : (x < y ? -1 : 1) * (sort.startsWith('-') ? -1 : 1)
  })
  const values = found.slice(startAt, startAt + maxResults).map((d) => present(c, d))
  const isLast = startAt + values.length >= found.length
  const url = new URL(c.view.api + '/dashboard' + (search ? '/search' : ''))
  url.search = q.toString()
  const link = (n: number) => {
    const other = new URL(url)
    other.searchParams.set('startAt', String(n))
    return other.href
  }
  const next = isLast || !maxResults ? undefined : link(startAt + maxResults)
  const info = { startAt, maxResults, total: found.length }
  return search ? { ...info, isLast, values, self: url.href, nextPage: next }
    : { ...info, dashboards: values, next, prev: startAt && maxResults ? link(Math.max(0, startAt - maxResults)) : undefined }
}

function arrange(d: MockDashboard, gadgets: Gadget[]) {
  d.gadgets = gadgets.sort((a, b) => a.position.column - b.position.column)
  const rows = [0, 0, 0]
  for (const g of d.gadgets) g.position.row = rows[g.position.column]!++
}

function place(c: Any, body: S['DashboardGadgetSettings'], add: boolean): Gadget {
  const d = find(c, true)
  const old = add ? undefined : d.gadgets.find((g) => g.id === Number(c.params.gadgetId))
  if (!add && !old) throw notFound('Gadget')
  if (!body || body.uri != null || old && body.moduleKey != null) bad('moduleKey')
  const moduleKey = old?.moduleKey ?? body.moduleKey
  if (!moduleKey || !modules.has(moduleKey)) return bad('moduleKey')
  const title = body.title ?? old?.title ?? modules.get(moduleKey)!
  if (typeof title !== 'string' || !title.trim() || [...title.trim()].length > 255) bad('title')
  const color = body.color ?? old?.color ?? 'blue'
  if (!['blue', 'red', 'yellow', 'green', 'cyan', 'purple', 'gray', 'white'].includes(color)) bad('color')
  const others = d.gadgets.filter((g) => g !== old)
  if (others.length >= 50) bad('gadget')
  const { column, row } = body.position ?? old?.position ?? { column: 0, row: others.filter((g) => !g.position.column).length }
  const inColumn = others.filter((g) => g.position.column === column)
  if (![0, 1, 2].includes(column) || !Number.isInteger(row) || row < 0 || row > inColumn.length) bad('position')
  const id = old?.id ?? c.state.nextId++
  const g = { id, title: title.trim(), color: color as Gadget['color'], moduleKey, position: { column, row } }
  if (!old) d.settings.set(id, new Map())
  inColumn.splice(row, 0, g)
  arrange(d, [...others.filter((x) => x.position.column !== column), ...inColumn])
  return g
}

function settings(c: Any, write = false) {
  const values = find(c, write).settings.get(Number(c.params.itemId))
  if (!values) throw notFound('Gadget')
  const key = c.params.propertyKey!
  if (key != null && (!key.trim() || key === '.' || key === '..' || /[\/\0]/.test(key) || new TextEncoder().encode(key).length > 255)) bad('propertyKey')
  return values
}

export const dashboardHandlers = {
  getAllDashboards: (c) => page(c, false),
  getDashboardsPaginated: (c) => page(c, true),
  getDashboard: (c) => present(c, find(c)),
  createDashboard: (c) => save(c, 'new'),
  copyDashboard: (c) => save(c, 'copy'),
  updateDashboard: (c) => save(c, 'edit'),
  deleteDashboard: (c) => {
    const d = find(c, true)
    c.state.dashboards.splice(c.state.dashboards.indexOf(d), 1)
    return undefined
  },
  setDashboardFavourite: (c) => { find(c).stars.add(c.state.me); return undefined },
  getHomePage: ({ state }) => {
    const d = state.dashboards.find((x) => x.id === state.homes.get(state.me))
    return d && seesFilter(state, d) ? { dashboardId: d.id } : {}
  },
  setHomeDashboard: (c) => { c.state.homes.set(c.state.me, find(c).id); return undefined },
  deleteHomeDashboard: (c) => {
    const { id } = find(c)
    if (c.state.homes.get(c.state.me) === id) c.state.homes.delete(c.state.me)
    return undefined
  },
  deleteDashboardFavourite: (c) => { find(c).stars.delete(c.state.me); return undefined },
  bulkEditDashboards: bulk,
  getAllAvailableDashboardGadgets: () => ({ gadgets: [...modules].map(([moduleKey, title]) => ({ moduleKey, title })) }),
  getAllGadgets: (c) => {
    const d = find(c)
    const keys = c.query.getAll('moduleKey').flatMap((v) => v.split(','))
    const ids = c.query.getAll('gadgetId').flatMap((v) => v.split(','))
    if (c.query.has('uri') || keys.some((k) => !modules.has(k))) bad('moduleKey')
    if (ids.some((id) => !/^[1-9]\d*$/.test(id))) bad('gadgetId')
    return { gadgets: d.gadgets.filter((g) => (!keys.length || keys.includes(g.moduleKey!)) && (!ids.length || ids.includes(String(g.id)))) }
  },
  addGadget: (c) => place(c, c.body, true),
  updateGadget: (c) => { place(c, c.body, false); return undefined },
  removeGadget: (c) => {
    const d = find(c, true), id = Number(c.params.gadgetId)
    if (!d.settings.delete(id)) throw notFound('Gadget')
    arrange(d, d.gadgets.filter((g) => g.id !== id))
    return undefined
  },
  getDashboardItemPropertyKeys: (c) => {
    const path = `${c.view.api}/dashboard/${c.params.dashboardId}/items/${c.params.itemId}/properties/`
    return { keys: [...settings(c).keys()].sort().map((key) => ({ key, self: path + encodeURIComponent(key) })) }
  },
  getDashboardItemProperty: (c) => {
    const values = settings(c), key = c.params.propertyKey!
    if (!values.has(key)) throw notFound('Property')
    return { key, value: values.get(key) }
  },
  setDashboardItemProperty: (c) => {
    const values = settings(c, true), key = c.params.propertyKey!
    const status = values.has(key) ? 200 : 201
    if (status === 201 && values.size >= 32) bad('propertyKey')
    if (new TextEncoder().encode(JSON.stringify(c.body)).length > 32768) bad('value')
    values.set(key, c.body)
    return Response.json({ key, value: c.body }, { status })
  },
  deleteDashboardItemProperty: (c) => {
    if (!settings(c, true).delete(c.params.propertyKey!)) throw notFound('Property')
    return undefined
  },
} satisfies Partial<Handlers>
