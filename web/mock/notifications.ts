import { securityOf, seesComment, seesIssue, watcherIds, type MockIssue, type MockNotification, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { findProject } from './permissions.ts'
import type { components } from '../src/api/schema'
import { nodes, type Doc, type Node } from '../src/richtext/doc.ts'

type Event = { assignee?: string | null; status?: boolean; changeId?: string; commentId?: string; mentioned?: string[]; inComment?: string[]; edited?: boolean }

const mentions = (doc: Doc | null | undefined) => {
  const read = (parts: Node[]): string[] => parts.flatMap((n) => [...(n.type === 'mention' && typeof n.attrs?.id === 'string' ? [n.attrs.id] : []), ...read(n.content ?? [])])
  return new Set(doc ? read(nodes(doc)) : [])
}
/** The people that a text mentions and the one before it didn't. */
export function mentioned(doc: Doc | null | undefined, before?: Doc | null) {
  const old = mentions(before)
  return [...mentions(doc)].filter((id) => !old.has(id))
}

const seesCommentOf = (state: State, issue: MockIssue, commentId: string | undefined, id: string) => {
  const comment = commentId && issue.comments.find((c) => c.id === commentId)
  return !comment || seesComment(state, issue, comment, id)
}
/** Deletes the messages about a comment for those who can't see it. */
export function forget(state: State, issue: MockIssue, commentId: string) {
  issue.notifications = issue.notifications.filter((n) => n.commentId !== commentId || seesCommentOf(state, issue, commentId, n.recipient))
}

export function notify(state: State, issue: MockIssue, event: Event) {
  const recipients = new Set((event.commentId && !event.edited) || event.status ? watcherIds(state, issue) : [])
  if (event.assignee && seesIssue(state, issue, event.assignee)) recipients.add(event.assignee)
  for (const id of [...event.mentioned ?? [], ...event.inComment ?? []]) if (seesIssue(state, issue, id)) recipients.add(id)
  recipients.delete(state.me)
  const created = new Date().toISOString()
  for (const recipient of recipients) {
    const allowed = seesCommentOf(state, issue, event.commentId, recipient)
    const inComment = allowed && !!event.inComment?.includes(recipient)
    const watching = watcherIds(state, issue).includes(recipient)
    // Each person hears about the first of these that they didn't turn off.
    const kind = [
      recipient === event.assignee && 'assignment', (inComment || event.mentioned?.includes(recipient)) && 'mention',
      watching && event.status && 'status', watching && allowed && event.commentId && !event.edited && 'comment',
    ].find((k): k is MockNotification['kind'] => !!k && (state.projectNotify.get(`${recipient} ${issue.projectId}`)?.[k] ?? state.notify.get(recipient)?.[k]) !== 'none')
    if (!kind) continue
    const commentId = kind === 'comment' || (kind === 'mention' && inComment) ? event.commentId : undefined
    const told = event.edited && issue.notifications.find((n) => n.commentId === event.commentId && n.recipient === recipient)
    if (told) {
      if (told.kind !== 'mention') Object.assign(told, { kind: 'mention', created, read: false })
      continue
    }
    issue.notifications.push({
      id: String(state.nextId++), recipient, actor: state.me, created, read: false,
      kind,
      commentId, changeId: event.changeId,
    })
  }
}

function visible(state: State) {
  const cutoff = Date.now() - 90 * 86400000
  return state.issues.flatMap((issue) => {
    if (!seesIssue(state, issue, state.me)) return []
    issue.notifications = issue.notifications.filter((n) => Date.parse(n.created) >= cutoff)
    return issue.notifications.filter((n) => n.recipient === state.me && seesCommentOf(state, issue, n.commentId, state.me)).map((n) => ({ n, issue }))
  }).sort((a, b) => Date.parse(b.n.created) - Date.parse(a.n.created) || Number(b.n.id) - Number(a.n.id))
}

function item(state: State, issue: MockIssue, n: MockNotification) {
  const { accountId, displayName } = state.users.find((user) => user.accountId === n.actor)!
  const status = n.kind === 'status' && issue.changes.find((c) => c.id === n.changeId)?.items.find((i) => i.field === 'status')
  return {
    securityLevel: securityOf(state, issue.projectId)?.levels.find(l => l.id === issue.level)?.name,
    id: n.id, issueKey: issue.key, summary: issue.summary, kind: n.kind, created: n.created, read: n.read,
    actor: { accountId, displayName }, commentId: n.commentId,
    ...(status && { fromStatus: status.from, toStatus: status.to }),
  }
}

const invalid = () => new ApiError(400, 'Invalid notification request.')
const positive = (s: unknown): s is string => typeof s === 'string' && /^[1-9]\d{0,18}$/.test(s) && BigInt(s) <= 9223372036854775807n
const micros = (n: MockNotification) => Date.parse(n.created) * 1000

const events = ['assignment', 'mention', 'status', 'comment']
type Choice = 'all' | 'app' | 'none'
type Schedule = components['schemas']['EmailSchedule']
const days = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday']

function checkSchedule({ timeZone, daily, quiet }: Schedule) {
  const fields: Record<string, string> = {}
  const time = /^([01]\d|2[0-3]):[03]0$/
  try {
    new Intl.DateTimeFormat('en', { timeZone })
    if (!timeZone) throw new RangeError()
  } catch {
    fields.timeZone = 'Send a time zone, such as Europe/Berlin.'
  }
  if (daily !== undefined && !time.test(daily)) fields.daily = 'Send a full or half hour, such as 08:30.'
  if (quiet && (!time.test(quiet.from) || !time.test(quiet.to) || quiet.from === quiet.to || !quiet.days?.length
    || new Set(quiet.days).size !== quiet.days.length || quiet.days.some((d) => !days.includes(d)))) fields.quiet = 'Send two different times and at least one day.'
  if (Object.keys(fields).length) throw new ApiError(400, '', fields)
}

export const notificationHandlers = {
  getNotificationSettings: ({ state }: { state: State }) => ({ assignment: 'all' as const, mention: 'all' as const, status: 'all' as const, comment: 'all' as const, ...state.notify.get(state.me) }),
  setNotificationSettings({ state, body }: { state: State; body: Record<string, 'all' | 'app' | 'none'> }) {
    if (Object.entries(body).some(([kind, choice]) => !events.includes(kind) || !['all', 'app', 'none'].includes(choice))) throw new ApiError(400, 'Send all, app or none for each event.')
    state.notify.set(state.me, { ...state.notify.get(state.me), ...body })
    return undefined
  },
  getProjectNotificationSettings: ({ state }: { state: State }) => state.projects.flatMap((p) => {
    const choices = state.projectNotify.get(`${state.me} ${p.id}`)
    try {
      findProject(state, p.id)
    } catch {
      return []
    }
    if (!choices || !Object.keys(choices).length) return []
    return [{ id: p.id, key: p.key, name: p.name, choices: { assignment: 'general' as const, mention: 'general' as const, status: 'general' as const, comment: 'general' as const, ...choices } }]
  }).sort((a, b) => a.name.localeCompare(b.name)),
  setProjectNotificationSettings({ state, params, body }: { state: State; params: Record<string, string>; body: Record<string, Choice | 'general'> }) {
    const key = `${state.me} ${findProject(state, params.projectIdOrKey).id}`
    if (Object.entries(body).some(([kind, choice]) => !events.includes(kind) || !['general', 'all', 'app', 'none'].includes(choice))) throw new ApiError(400, 'Send general, all, app or none for each event.')
    const all = Object.entries({ ...state.projectNotify.get(key), ...body })
    state.projectNotify.set(key, Object.fromEntries(all.filter((entry): entry is [string, Choice] => entry[1] !== 'general')))
    return undefined
  },
  getEmailSchedule: ({ state }: { state: State }): Schedule => state.schedules.get(state.me) ?? { timeZone: 'UTC' },
  setEmailSchedule({ state, body }: { state: State; body: Schedule }) {
    checkSchedule(body)
    state.schedules.set(state.me, body)
    return undefined
  },
  getNotifications({ state, query }: { state: State; query: URLSearchParams }) {
    for (const key of query.keys()) {
      if (!['unread', 'maxResults', 'cursor'].includes(key) || query.getAll(key).length !== 1) throw invalid()
    }
    const unread = query.get('unread') ?? 'false'
    const max = query.get('maxResults') ?? '50'
    if (!['true', 'false'].includes(unread) || !positive(max)) throw invalid()
    const size = Math.min(100, Number(max))
    let rows = visible(state).filter(({ n }) => unread === 'false' || !n.read)
    if (query.has('cursor')) {
      const parts = query.get('cursor')!.split('.')
      const [time, id] = parts
      if (parts.length !== 2 || !positive(time) || !positive(id) || BigInt(time) > 253402300799999999n) throw invalid()
      rows = rows.filter(({ n }) => micros(n) < Number(time) || (micros(n) === Number(time) && Number(n.id) < Number(id)))
    }
    const values = rows.slice(0, size).map(({ issue, n }) => item(state, issue, n))
    const last = rows[size - 1]?.n
    return { values, ...(last && rows.length > size && { nextCursor: `${micros(last)}.${last.id}` }) }
  },
  getNotificationCount({ state }: { state: State }) {
    return { count: Math.min(100, visible(state).filter(({ n }) => !n.read).length) }
  },
  setNotificationRead({ state, params, body }: { state: State; params: Record<string, string>; body: unknown }) {
    if (!body || typeof body !== 'object' || !('read' in body) || typeof body.read !== 'boolean') throw invalid()
    const found = visible(state).find(({ n }) => n.id === params.id)
    if (!found) throw notFound('The notification')
    found.n.read = body.read
    return undefined
  },
  readNotifications({ state, body }: { state: State; body: unknown }) {
    if (!body || typeof body !== 'object' || !('through' in body) || !positive(body.through)) throw invalid()
    const rows = visible(state)
    const index = rows.findIndex(({ n }) => n.id === body.through)
    if (index < 0) throw notFound('The notification')
    for (const { n } of rows.slice(index)) n.read = true
    return undefined
  },
}
