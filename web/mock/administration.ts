import { randomUUID } from 'node:crypto'
import type { components } from '../src/api/schema'
import type { State } from './data.ts'
import { ApiError } from './errors.ts'
import type { Handlers } from './handlers.ts'

type Schema = components['schemas']
type Operations = 'getServerConfiguration' | 'getBanner' | 'setBanner' | 'getAnnouncement' | 'getServerSettings' | 'setServerSettings' | 'getAuditRecords'

export function initialAudit(): Schema['AuditRecordBean'][] {
  return [{
    id: 1, authorKey: 'user-ada', description: 'Ada Bello', category: 'projects', summary: 'created',
    created: new Date().toISOString(), eventSource: 'api',
    objectItem: { typeName: 'projects', id: '10000', name: 'Demo', parentId: '10000' },
    changedValues: [{ fieldName: 'key', changedTo: 'DEMO' }],
  }]
}

function admin(state: State) {
  if (!state.admins.has(state.me)) throw new ApiError(403)
}

function save(state: State, days: number, update: Schema['AnnouncementBannerConfigurationUpdate'] = {}) {
  admin(state)
  if (!Number.isInteger(days) || days < 30 || days > 3650) throw new ApiError(400, '', { days: 'Enter 30 to 3650 days.' })
  const before = state.banner
  const { message = before.message!, visibility = before.visibility!, isEnabled = before.isEnabled, isDismissible = before.isDismissible } = update
  if (visibility !== 'private' && visibility !== 'public') throw new ApiError(400)
  if (typeof message !== 'string' || [...message].length > 500 || message.includes('\0') || (isEnabled && !message.trim())) throw new ApiError(400, '', { message: 'Check the announcement.' })
  const banner = { message, visibility, isEnabled, isDismissible, hashId: message === before.message ? before.hashId : randomUUID() } satisfies Schema['AnnouncementBannerConfiguration']
  const old = { ...before, days: state.auditDays }
  const changedValues: Schema['ChangedValueBean'][] = []
  for (const [fieldName, value] of Object.entries({ ...banner, days })) {
    const previous = old[fieldName as keyof typeof old]
    if (fieldName !== 'hashId' && value !== previous) changedValues.push(fieldName === 'message' ? { fieldName } : { fieldName, changedFrom: String(previous), changedTo: String(value) })
  }
  if (changedValues.length) state.audit.unshift({
    id: state.audit.length + 1, authorKey: state.me, description: state.users.find(u => u.accountId === state.me)?.displayName,
    created: new Date().toISOString(), category: 'settings', summary: 'changed', eventSource: 'api',
    objectItem: { typeName: 'server_settings', id: 'true' }, changedValues,
  })
  state.banner = banner
  state.auditDays = days
}

export const administrationHandlers: Pick<Handlers, Operations> = {
  getServerConfiguration: () => ({
    attachmentsEnabled: true, issueLinkingEnabled: true, subTasksEnabled: true, timeTrackingEnabled: true,
    votingEnabled: true, watchingEnabled: true, unassignedIssuesAllowed: true,
    timeTrackingConfiguration: { workingHoursPerDay: 8, workingDaysPerWeek: 5, defaultUnit: 'minute', timeFormat: 'pretty' },
  }),
  getBanner: ({ state }) => { admin(state); return state.banner },
  setBanner: ({ state, body }) => { save(state, state.auditDays, body); return undefined },
  getAnnouncement: ({ state }) => state.banner.isEnabled && (state.signedIn || state.banner.visibility === 'public')
    ? Response.json(state.banner) : new Response(null, { status: 204 }),
  getServerSettings: ({ state }) => { admin(state); return { days: state.auditDays, timeZone: 'UTC', banner: state.banner } },
  setServerSettings: ({ state, body }) => { save(state, body.days, body.banner); return undefined },
  getAuditRecords: ({ state, query }) => {
    admin(state)
    const offset = Number(query.get('offset') ?? 0)
    const limit = Number(query.get('limit') ?? 1000)
    const { filter = '', actor, category, from, to } = Object.fromEntries(query)
    if (!Number.isInteger(offset) || offset < 0 || offset > 2147483647 || !Number.isInteger(limit) || limit < 1 || limit > 1000 || filter.includes('\0')) throw new ApiError(400)
    for (const day of [from, to]) if (day && (!/^\d{4}-\d{2}-\d{2}$/.test(day) || !Number.isFinite(Date.parse(day)) || new Date(day).toISOString().slice(0, 10) !== day)) throw new ApiError(400)
    if (from && to && from > to) throw new ApiError(400)
    const records = state.audit.filter(entry => {
      const date = entry.created!.slice(0, 10)
      return (!from || date >= from) && (!to || date <= to) && (!category || category === entry.category)
        && (!actor || entry.authorKey === actor || entry.description?.toLowerCase() === actor.toLowerCase())
        && filter.toLowerCase().split(/\s+/).every(word => JSON.stringify(entry).toLowerCase().includes(word))
    })
    return { offset, limit, total: records.length, records: records.slice(offset, offset + limit) }
  },
}
