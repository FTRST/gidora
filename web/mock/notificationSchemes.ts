import { seesIssue, visibleUsers, watcherIds, type NotificationScheme, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { findIssue, type Handlers } from './handlers.ts'
import { groupReaders, mentionable, send } from './notifications.ts'
import { schemeOf } from './recipients.ts'
import { can, findProject, requireAccess } from './permissions.ts'
import type { components } from '../src/api/schema'

type S = components['schemas']
type Line = NotificationScheme['lines'][number]
type Sent = S['NotificationSchemeEventDetails'][]

const eventNames = new Map([[1, 'Issue created'], [2, 'Issue edited'], [3, 'Assignee changed'], [4, 'Issue finished'], [7, 'Issue reopened'], [13, 'Status changed otherwise'], [6, 'Comment added'], [14, 'Comment edited'], [10, 'Work logged']])
const bad = (message: string) => new ApiError(400, '', { notificationSchemeEvents: message })
function admin(state: State) {
  if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only server administrators can manage notification schemes.')
}
const managed = (state: State) => state.projects.filter((p) => can(state, 'BROWSE_PROJECTS', p.id) && (can(state, 'ADMINISTER') || can(state, 'ADMINISTER_PROJECTS', p.id)))
const using = (state: State, s: NotificationScheme) => managed(state).filter((p) => schemeOf(state, p.id) === s)
const visible = (state: State) => state.notificationSchemes.filter((s) => can(state, 'ADMINISTER') || using(state, s).length)
  .sort((a, b) => Number(b.id === 1) - Number(a.id === 1) || a.name.localeCompare(b.name))
function find(state: State, id: unknown) {
  const s = visible(state).find((x) => x.id === Number(id))
  if (!s) throw notFound('The notification scheme')
  return s
}

function lineInfo(state: State, wants: (part: string) => boolean, { id, kind, value }: Line): S['EventNotification'] {
  const line = { id, notificationType: kind, ...(value && { parameter: value, recipient: value }) }
  if (kind === 'Group') {
    const name = state.groups.find((g) => g.groupId === value)?.name
    return { ...line, parameter: name, ...(wants('group') && { group: { groupId: value!, name } }) }
  }
  const role = kind === 'ProjectRole' && state.roles.find((r) => String(r.id) === value)
  const user = kind === 'User' && visibleUsers(state).find((u) => u.accountId === value)
  const field = kind === 'UserCustomField' && state.fields.find((f) => f.id === value)
  return {
    ...line, ...(role && wants('projectRole') && { projectRole: { id: role.id, name: role.name } }),
    ...(user && wants('user') && { user: { accountId: user.accountId, displayName: user.displayName, active: user.active } }),
    // A field in the trash tells nobody, so it has no details.
    ...(field && !field.trashed && wants('field') && { field: { id: field.id, name: field.name, custom: true } }),
  }
}
function info(state: State, api: string, s: NotificationScheme, query: URLSearchParams): S['NotificationScheme'] {
  const parts = (query.get('expand') ?? '').split(',')
  const wants = (part: string) => parts.includes(part) || parts.includes('all')
  const events = [...eventNames].map(([id, name]) => ({ event: { id, name }, notifications: s.lines.filter((l) => l.event === id).map((l) => lineInfo(state, wants, l)) }))
  return {
    id: s.id, name: s.name, description: s.description, version: s.version, default: s.id === 1, self: `${api}/notificationscheme/${s.id}`,
    projects: using(state, s).map((p) => Number(p.id)),
    ...(['notificationSchemeEvents', 'field', 'group', 'projectRole', 'user'].some(wants) && { notificationSchemeEvents: events.filter((e) => e.notifications.length) }),
  }
}

const same = (a: Omit<Line, 'id'>, b: Omit<Line, 'id'>) => a.event === b.event && a.kind === b.kind && a.value === b.value
/** Checks what a request says about events. `old` are lines that may stay although nobody could add them now. */
function read(state: State, sent: Sent, old: Line[] = []): Line[] {
  const lines = sent.flatMap(({ event, notifications }) => (notifications ?? []).map(({ notificationType: kind = '', parameter = '' }) => {
    const id = Number(event?.id)
    if (!eventNames.has(id)) throw bad('Choose one of the events that this server has.')
    const named: Record<string, string | undefined> = {
      User: state.users.find((u) => u.accountId === parameter)?.accountId,
      Group: state.groups.find((g) => g.name === parameter)?.groupId,
      ProjectRole: state.roles.some((r) => String(r.id) === parameter) ? parameter : undefined,
      UserCustomField: state.fields.find((f) => f.id === parameter && ['userpicker', 'multiuserpicker'].includes(f.kind))?.id,
    }
    if (!(kind in named) && !['CurrentAssignee', 'Reporter', 'ProjectLead', 'AllWatchers'].includes(kind)) throw bad('Choose a known recipient.')
    if (kind in named ? !named[kind] : parameter) throw bad('Choose an existing person, group, role or field.')
    const line = { event: id, kind: kind as Line['kind'], value: named[kind] }
    const before = old.find((l) => same(l, line))
    if (!before && kind === 'UserCustomField' && state.fields.find((f) => f.id === parameter)?.trashed) throw bad('Choose an active people field.')
    return { id: before?.id ?? state.nextId++, ...line }
  }))
  if (lines.some((l, n) => lines.findIndex((x) => same(x, l)) !== n)) throw bad('Send each recipient of an event only once.')
  return lines
}
function checkText(state: State, { name, description }: { name?: string; description?: string }, old?: NotificationScheme) {
  if (name !== undefined || !old) {
    const text = name?.trim() ?? ''
    if (!text || [...text].length > 80) throw new ApiError(400, '', { name: 'Enter a name of up to 80 characters.' })
    if (state.notificationSchemes.some((s) => s !== old && s.name.toLowerCase() === text.toLowerCase())) throw new ApiError(400, '', { name: 'Another notification scheme uses this name.' })
  }
  if ([...(description ?? '')].length > 4000) throw new ApiError(400, '', { description: 'Enter up to 4,000 characters.' })
}
function page<T>(query: URLSearchParams, self: string, all: T[]) {
  const startAt = Number(query.get('startAt') ?? 0)
  const maxResults = Math.min(50, Number(query.get('maxResults') ?? 50))
  if (![startAt, maxResults].every((n) => Number.isSafeInteger(n) && n >= 0)) throw new ApiError(400, 'startAt and maxResults must be whole numbers.')
  return { self, startAt, maxResults, total: all.length, isLast: startAt + maxResults >= all.length, values: all.slice(startAt, startAt + maxResults) }
}
const allows = (query: URLSearchParams, name: string, id: unknown) => !query.has(name) || query.getAll(name).includes(String(id))

/** Gives a project another scheme, in an update of the project. */
export function chooseNotifications(state: State, project: string, scheme?: number) {
  if (scheme === undefined) return
  requireAccess(state, project, 'ADMINISTER')
  if (!state.notificationSchemes.some((s) => s.id === scheme)) throw new ApiError(400, '', { notificationScheme: 'Choose an existing notification scheme.' })
  state.projectNotifications.set(project, scheme)
}

export const notificationSchemeHandlers = {
  getEvents: ({ state }) => {
    admin(state)
    return [...eventNames].map(([id, name]) => ({ id, name }))
  },
  getNotificationSchemes: ({ state, view, query }) => page(query, `${view.api}/notificationscheme`, visible(state)
    .filter((s) => allows(query, 'id', s.id) && (query.get('onlyDefault') !== 'true' || s.id === 1) && (!query.has('projectId') || using(state, s).some((p) => allows(query, 'projectId', p.id))))
    .map((s) => info(state, view.api, s, query))),
  createNotificationScheme: ({ state, body }) => {
    admin(state)
    checkText(state, body)
    const lines = read(state, body.notificationSchemeEvents ?? [])
    const id = state.nextId++
    state.notificationSchemes.push({ id, name: body.name!.trim(), description: body.description ?? '', version: 1, lines })
    return { id: String(id) }
  },
  getNotificationSchemeToProjectMappings: ({ state, view, query }) => page(query, `${view.api}/notificationscheme/project`, managed(state)
    .map((p) => ({ notificationSchemeId: String(schemeOf(state, p.id).id), projectId: p.id }))
    .filter((m) => allows(query, 'notificationSchemeId', m.notificationSchemeId) && allows(query, 'projectId', m.projectId))),
  getNotificationScheme: ({ state, view, query, params }) => info(state, view.api, find(state, params.id), query),
  updateNotificationScheme: ({ state, params, body }) => {
    admin(state)
    const s = find(state, params.id)
    const { name, description, version, notificationSchemeEvents: events } = body as { name?: string; description?: string; version?: number; notificationSchemeEvents?: Sent }
    if (version !== undefined && version !== s.version) throw new ApiError(409, 'The notification scheme changed. Read it again.')
    checkText(state, { name, description }, s)
    const lines = events ? read(state, events, s.lines) : s.lines
    Object.assign(s, { lines, name: name?.trim() ?? s.name, description: description ?? s.description, version: s.version + 1 })
    return undefined
  },
  addNotifications: ({ state, params, body }) => {
    admin(state)
    const s = find(state, params.id)
    const lines = read(state, body.notificationSchemeEvents ?? [])
    if (!lines.length) throw bad('Send at least one event with a recipient.')
    if (lines.some((l) => s.lines.some((x) => same(x, l)))) throw bad('The event has this recipient already.')
    s.lines.push(...lines)
    s.version++
    return undefined
  },
  deleteNotificationScheme: ({ state, params }) => {
    admin(state)
    const s = find(state, params.notificationSchemeId)
    const trash = state.trash.filter((x) => state.projectNotifications.get(x.project.id) === s.id)
    if (trash.length) throw new ApiError(400, '', { trash: trash.map((x) => x.project.key).sort().join(', ') })
    if (s.id === 1 || using(state, s).length) throw new ApiError(400, 'The notification scheme is in use.')
    state.notificationSchemes.splice(state.notificationSchemes.indexOf(s), 1)
    return undefined
  },
  removeNotificationFromNotificationScheme: ({ state, params }) => {
    admin(state)
    const s = find(state, params.notificationSchemeId)
    const line = s.lines.findIndex((l) => l.id === Number(params.notificationId))
    if (line < 0) throw notFound('The notification')
    s.lines.splice(line, 1)
    s.version++
    return undefined
  },
  getNotificationSchemeForProject: ({ state, view, query, params }) => {
    const p = findProject(state, String(params.projectKeyOrId).toUpperCase())
    requireAccess(state, p.id)
    return info(state, view.api, schemeOf(state, p.id), query)
  },
  notify: ({ state, params, body }) => {
    const issue = findIssue(state, String(params.issueIdOrKey))
    if (!issue) throw notFound('The issue')
    requireAccess(state, issue.projectId, 'ADD_COMMENTS', issue)
    const text = [body.subject?.trim(), body.textBody?.trim()].filter(Boolean).join('\n')
    if (!body.textBody?.trim() || [...text].length > 1000) throw new ApiError(400, '', { textBody: 'Enter a message of up to 1,000 characters as plain text.' })
    const wrong = (message: string) => new ApiError(400, '', { to: message })
    const { to } = body
    const known = visibleUsers(state)
    const users = (to?.users ?? []).map((u) => u.accountId!)
    if (users.some((id) => !known.some((u) => u.accountId === id))) throw wrong('Choose people who have an account.')
    const groups = [...(to?.groupIds ?? []), ...(to?.groups ?? []).map((g) => g.groupId ?? state.groups.find((x) => x.name === g.name)?.groupId)]
      .map((id) => mentionable(state, issue.projectId).find((g) => g.groupId === id))
    if (groups.includes(undefined)) throw wrong('Choose groups that have a role in the project.')
    const targets = new Set([
      ...(to?.assignee && issue.assignee ? [issue.assignee] : []), ...(to?.reporter ? [issue.reporter] : []), ...(to?.watchers ? watcherIds(state, issue) : []),
      ...(to?.voters ? issue.voters : []), ...users, ...groups.flatMap((g) => groupReaders(state, g!, (id) => seesIssue(state, issue, id)) ?? []),
    ])
    targets.delete(state.me)
    if ((!targets.size && !groups.length) || targets.size > 100) throw wrong('Choose up to 100 other people.')
    const sent = (state.messagesSent.get(state.me) ?? []).filter((time) => time > Date.now() - 3_600_000)
    if (sent.length >= 30) throw new ApiError(429, 'You sent many messages in the last hour. Try again later.')
    state.messagesSent.set(state.me, [...sent, Date.now()])
    send(state, issue, [...targets], text)
    return undefined
  },
} satisfies Partial<Handlers>
