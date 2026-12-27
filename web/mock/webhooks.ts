import type { components } from '../src/api/schema'
import type { OperationId } from './contract.ts'
import type { State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context } from './handlers.ts'
import { parse } from './jql.ts'

type Schemas = components['schemas']
/** The mock keeps the secret only to know that there is one, and sends nothing. */
export type MockWebhook = Omit<Schemas['SiteWebhook'], 'owner' | 'signed' | 'state'> & { ownerId: string; secret: string }
type Request = Pick<Context<OperationId>, 'state' | 'view' | 'params'>

const kinds: string[] = [
  ...['created', 'updated', 'deleted'].flatMap((k) => [`jira:issue_${k}`, `comment_${k}`, `sprint_${k}`, `project_${k}`]),
  'attachment_created', 'attachment_deleted', 'sprint_started', 'sprint_closed', 'project_soft_deleted', 'project_restored_deleted',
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
function show({ state, view }: Request, { ownerId, secret, ...w }: MockWebhook): Schemas['SiteWebhook'] {
  const owned = state.admins.has(ownerId)
  return { ...w, signed: secret !== '', state: !w.active ? 'off' : owned ? 'on' : 'ownerLost', owner: view.user(state.users.find((u) => u.accountId === ownerId)!) }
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
  return { ...w, name, url, events, secret, jql, active, lost: active && !w.active ? 0 : w.lost, ownerId: body.takeOver ? state.me : w.ownerId }
}

export const webhookHandlers = {
  getWebhooks(c: Request) {
    admin(c.state)
    return [...c.state.webhooks].sort((a, b) => a.name.localeCompare(b.name)).map((w) => show(c, w))
  },
  createWebhook(c: Request & { body: Schemas['NewWebhook'] }) {
    admin(c.state)
    if (c.state.webhooks.length >= 50) throw new ApiError(409, 'There can be at most 50 webhooks. Delete one first.')
    const empty: MockWebhook = { id: '', name: '', url: '', events: [], jql: '', secret: '', active: true, ownerId: c.state.me, created: new Date().toISOString(), waiting: 0, lost: 0 }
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
}
