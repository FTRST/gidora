import type { components } from '../src/api/schema'
import type { OperationId } from './contract.ts'
import type { State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context } from './handlers.ts'
import { parse } from './jql.ts'

type Schemas = components['schemas']
/** One try. The mock sends nothing itself, so new webhooks have none. */
type Delivery = Omit<Schemas['WebhookDelivery'], 'about'> & { about: Omit<Schemas['WebhookDelivery']['about'], 'name'> }
/** The mock keeps the secret only to know that there is one. */
export type MockWebhook = Omit<Schemas['SiteWebhook'], 'owner' | 'signed' | 'state'> & { ownerId: string; secret: string; deliveries: Delivery[] }
type Request = Pick<Context<OperationId>, 'state' | 'view' | 'params'>

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()
/** One that works and one that doesn't. */
export function initialWebhooks(): MockWebhook[] {
  const base = { waiting: 0, lost: 0, active: true, ownerId: 'user-ada', jql: '', created: ago(9000) }
  const make = (id: number, event: Schemas['WebhookEvent'], type: 'issue' | 'sprint' | 'project', about: string, minutes: number, more: Partial<Delivery>): Delivery => ({
    id: String(id), identifier: `00000000-0000-4000-8000-0000000000${id}`, event, about: { type, id: about }, happened: ago(minutes), time: ago(minutes), milliseconds: 84, attempt: 1, waiting: false, again: true, ...more,
  })
  return [
    { ...base, id: '1', name: 'Build server', url: 'https://build.example.com/hooks/gidora', events: ['jira:issue_created', 'jira:issue_updated', 'jira:issue_deleted', 'project_updated'], secret: 'a secret of enough length', lost: 1,
      lastTry: { time: ago(5), status: 200 },
      deliveries: [
        make(15, 'jira:issue_updated', 'issue', '20000', 5, { status: 200 }),
        make(14, 'jira:issue_deleted', 'issue', '999', 40, { status: 204, again: false }),
        make(13, 'jira:issue_created', 'issue', '20001', 90, { status: 404 }),
        make(12, 'project_updated', 'project', '10000', 120, { status: 200, attempt: 2, happened: ago(121) }),
        { ...make(11, 'project_updated', 'project', '10000', 121, { problem: 'timeout', milliseconds: 10_000, again: false }), identifier: '00000000-0000-4000-8000-000000000012' },
      ] },
    { ...base, id: '2', name: 'Team chat', url: 'https://chat.example.com/gidora', events: ['comment_created'], secret: '', waiting: 2, failingSince: ago(200),
      lastTry: { time: ago(3), problem: 'connection' },
      deliveries: [make(21, 'comment_created', 'issue', '20000', 3, { problem: 'connection', attempt: 3, happened: ago(200), waiting: true, again: false })] },
  ]
}

const kinds: string[] = [
  ...['created', 'updated', 'deleted'].flatMap((k) => [`jira:issue_${k}`, `comment_${k}`, `worklog_${k}`, `sprint_${k}`, `project_${k}`]),
  'attachment_created', 'attachment_deleted', 'sprint_started', 'sprint_closed', 'project_soft_deleted', 'project_restored_deleted', 'project_archived', 'project_restored_archived',
]

function admin(state: State) {
  if (!state.admins.has(state.me)) throw new ApiError(403, 'Only server administrators can manage webhooks.')
}
function find({ state, params }: Request) {
  admin(state)
  const found = state.webhooks.find((w) => w.id === params.id)
  if (!found) throw notFound('The webhook')
  return found
}
function show({ state, view }: Request, { ownerId, secret, deliveries: _, ...w }: MockWebhook): Schemas['SiteWebhook'] {
  const owned = state.admins.has(ownerId)
  return { ...w, signed: secret !== '', state: !w.active ? (w.queryProblem ? 'invalidQuery' : w.failingSince ? 'unreachable' : 'off') : !owned ? 'ownerLost' : w.failingSince ? 'failing' : 'on', owner: view.user(state.users.find((u) => u.accountId === ownerId)!) }
}
function apply(state: State, w: MockWebhook, body: Schemas['WebhookChange']) {
  const errors: Record<string, string> = {}
  const name = body.name?.trim() ?? w.name
  if (!name || [...name].length > 100) errors.name = 'Enter a name of up to 100 characters.'
  const url = body.url?.trim() ?? w.url
  if (!URL.canParse(url) || !url.startsWith('https://')) errors.url = 'Enter an address that starts with https://, with at most 2,048 characters.'
  const events = body.events ?? w.events
  if (!events.length || new Set(events).size < events.length || events.some((e) => !kinds.includes(e))) errors.events = 'Choose known events, each once.'
  const secret = body.secret ?? w.secret
  if (secret && ([...secret].length < 16 || [...secret].length > 255)) errors.secret = 'Use 16 to 255 characters.'
  const jql = body.jql?.trim() ?? w.jql
  try {
    parse(jql, state)
  } catch (e) {
    if (!(e instanceof Error)) throw e
    errors.jql = e.message
  }
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
  const active = body.active ?? w.active
  const changed = { ...w, name, url, events, secret, jql, active, ownerId: body.takeOver ? state.me : w.ownerId }
  if (active !== w.active) Object.assign(changed, { waiting: 0, lost: active ? 0 : w.lost + w.waiting, failingSince: undefined, queryProblem: undefined })
  else if (url !== w.url) changed.failingSince = undefined
  return changed
}

/** The key or name, while it exists. Only administrators ask, and they see everything. */
function nameOf(state: State, { type, id }: Delivery['about']) {
  if (type === 'sprint') return state.sprints.find((s) => String(s.id) === id)?.name
  return type === 'issue' ? state.issues.find((i) => i.id === id)?.key : state.projects.find((p) => p.id === id)?.name
}

export const webhookHandlers = {
  getWebhooks(c: Request) {
    admin(c.state)
    return [...c.state.webhooks].sort((a, b) => a.name.localeCompare(b.name)).map((w) => show(c, w))
  },
  createWebhook(c: Request & { body: Schemas['NewWebhook'] }) {
    admin(c.state)
    if (c.state.webhooks.length >= 50) throw new ApiError(409, 'There can be at most 50 webhooks. Delete one first.')
    const empty: MockWebhook = { id: '', name: '', url: '', events: [], jql: '', secret: '', active: true, ownerId: c.state.me, created: new Date().toISOString(), waiting: 0, lost: 0, deliveries: [] }
    const made = { ...apply(c.state, empty, c.body), id: String(c.state.nextId++) }
    c.state.webhooks.push(made)
    return show(c, made)
  },
  getWebhook: (c: Request) => show(c, find(c)),
  changeWebhook(c: Request & { body: Schemas['WebhookChange'] }) {
    const w = find(c)
    return show(c, Object.assign(w, apply(c.state, w, c.body)))
  },
  deleteWebhook(c: Request) {
    const found = find(c)
    c.state.webhooks = c.state.webhooks.filter((w) => w !== found)
    return undefined
  },
  testWebhook(c: Request): Schemas['WebhookTry'] {
    find(c)
    return { time: new Date().toISOString(), status: 200 }
  },
  getWebhookDeliveries(c: Request & { query: URLSearchParams }): Schemas['WebhookDeliveries'] {
    const all = find(c).deliveries
    const startAt = Number(c.query.get('startAt') ?? 0), maxResults = Math.min(100, Number(c.query.get('maxResults') ?? 20))
    const values = all.slice(startAt, startAt + maxResults).map((d) => {
      const name = nameOf(c.state, d.about)
      return { ...d, about: { ...d.about, name }, again: d.again && !!name }
    })
    return { values, startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length }
  },
  // The queue isn't imitated: the event arrives at once.
  sendWebhookAgain(c: Request) {
    const w = find(c)
    const found = w.deliveries.find((d) => d.id === c.params.deliveryId)
    if (!found) throw notFound('The delivery')
    const same = w.deliveries.filter((d) => d.identifier === found.identifier)
    const reason = !w.active ? 'off' : !c.state.admins.has(w.ownerId) ? 'owner' : same.some((d) => d.waiting) ? 'waiting'
      : found.event.endsWith('_deleted') && found.event !== 'project_restored_deleted' || !nameOf(c.state, found.about) ? 'gone' : ''
    if (reason) throw new ApiError(409, '', { [reason]: 'This event can’t be sent again.' })
    const attempt = Math.max(...same.map((d) => d.attempt)) + 1
    for (const d of same) d.again = false
    const time = new Date().toISOString()
    w.deliveries.unshift({ ...found, id: String(c.state.nextId++), time, milliseconds: 91, attempt, status: 200, problem: undefined, again: true })
    w.lastTry = { time, status: 200 }
    w.failingSince = undefined
    return undefined
  },
}
