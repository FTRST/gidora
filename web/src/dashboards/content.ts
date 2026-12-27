import { api, type Schemas } from '../api/client'
import type { Gadget } from './arrange'
import { readFields } from './fields'
import { canShow, property, readConfig, type Config } from './settings'

export const myOpenIssues = 'assignee = currentUser() AND statusCategory != Done ORDER BY priority DESC, updated DESC'
export const recentlyChanged = 'ORDER BY updated DESC'

type Filter = { id: string; name: string }
type Issues = { kind: 'issues'; jql: string; columns: string[]; issues: Schemas['IssueBean'][]; total: number; fields: Schemas['FieldDetails'][]; filter?: Filter }
type Counts = { kind: 'counts'; field: string; counts: Schemas['IssueCounts']; fields: Schemas['FieldDetails'][]; filter?: Filter }
export type Content = Issues | Counts | { kind: 'text'; text: string }
/** Why there is nothing to show. `unset` waits for settings, `later` for a version that knows this gadget. */
export type Problem = 'missing' | 'refused' | 'slow' | 'failed' | 'unset' | 'later'

class Stop extends Error {
  readonly why: Problem
  constructor(why: Problem) {
    super(why)
    this.why = why
  }
}
/** What a refused request says about the filter or the query. */
function check<T>({ data, response }: { data?: T; response: Response }): T {
  if (data !== undefined) return data
  throw new Stop(response.status === 404 ? 'missing' : response.status === 400 ? 'refused' : response.status === 503 ? 'slow' : 'failed')
}

export async function readIssues(jql: string, { columns, rows }: Pick<Config, 'columns' | 'rows'>, signal: AbortSignal): Promise<Issues> {
  const [page, count, fields] = await Promise.all([
    api.POST('/rest/api/3/search/jql', { signal, body: { jql, fields: ['summary', 'security', ...columns], maxResults: rows } }),
    api.POST('/rest/api/3/search/approximate-count', { signal, body: { jql } }),
    // Only fields that people added need a name from the server.
    columns.some((c) => c.startsWith('customfield_')) ? readFields() : [],
  ])
  return { kind: 'issues', jql, columns, fields, issues: check(page).issues ?? [], total: check(count).count ?? 0 }
}

async function readFilter(id: string, signal: AbortSignal) {
  const { name = '', jql } = check(await api.GET('/rest/api/3/filter/{id}', { signal, params: { path: { id: Number(id) } } }))
  // The query is missing if it names something that this person can't see.
  if (jql === undefined) throw new Stop('refused')
  return { filter: { id, name }, jql }
}

async function readAll(dashboard: number, gadget: Gadget, signal: AbortSignal): Promise<Content> {
  if (!canShow(gadget.moduleKey)) throw new Stop('later')
  const config = await readSettings(dashboard, gadget.id, signal)
  switch (gadget.moduleKey) {
    case 'gidora:my-issues': return readIssues(myOpenIssues, config, signal)
    case 'gidora:filter-results': {
      if (!config.filterId) throw new Stop('unset')
      const { filter, jql } = await readFilter(config.filterId, signal)
      return { ...await readIssues(jql, config, signal), filter }
    }
    case 'gidora:field-counts': {
      const filter = config.filterId ? (await readFilter(config.filterId, signal)).filter : undefined
      const answer = await api.POST('/rest/gidora/1/issue-counts', { signal, body: { field: config.field, maxValues: config.values, ...(filter && { filterId: filter.id }) } })
      // A field that was deleted, or that the API named wrongly.
      if ((answer.error as Schemas['ErrorCollection'] | undefined)?.errors?.field) throw new Stop('unset')
      return { kind: 'counts', field: config.field, counts: check(answer), fields: config.field.startsWith('cf[') ? await readFields() : [], filter }
    }
  }
  if (!config.text.trim()) throw new Stop('unset')
  return { kind: 'text', text: config.text }
}

/** Gives what was read, or says why there is nothing. */
export async function attempt(read: Promise<Content>): Promise<Content | Problem> {
  try {
    return await read
  } catch (error) {
    return error instanceof Stop ? error.why : 'failed'
  }
}

export const readContent = (dashboard: number, gadget: Gadget, signal: AbortSignal) => attempt(readAll(dashboard, gadget, signal))

export async function readSettings(dashboard: number, gadget: number, signal?: AbortSignal) {
  const { data, response } = await api.GET('/rest/api/3/dashboard/{dashboardId}/items/{itemId}/properties/{propertyKey}', {
    signal, params: { path: { dashboardId: String(dashboard), itemId: String(gadget), propertyKey: property } },
  })
  // Without settings it uses the usual ones.
  if (!data && response.status !== 404) throw new Stop('failed')
  return readConfig(data?.value)
}

/** The query for the issues behind one number. */
export const narrowed = (jql: string, clause: string) => (jql ? `(${jql}) AND ${clause}` : clause)

/** The search page with a query of its own. */
export const search = (jql: string) => ({ path: '/search', query: { jql } })
