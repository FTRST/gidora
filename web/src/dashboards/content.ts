import { api, type Schemas } from '../api/client'
import type { Gadget } from './arrange'
import { check, Stop, type Problem } from './problems'
import { readReport, type Report } from './reports'
import { sharedReads, type Read } from './queue'
import { readFields } from './fields'
import { canShow, property, readConfig, type Config } from './settings'

export const myOpenIssues = 'assignee = currentUser() AND statusCategory != Done ORDER BY priority DESC, updated DESC'
export const recentlyChanged = 'ORDER BY updated DESC'

type Filter = { id: string; name: string }
type Issues = { kind: 'issues'; jql: string; columns: string[]; issues: Schemas['IssueBean'][]; total: number; fields: Schemas['FieldDetails'][]; filter?: Filter }
type Counts = { kind: 'counts'; field: string; counts: Schemas['IssueCounts']; fields: Schemas['FieldDetails'][]; filter?: Filter }
export type { Problem }
export type Content = Report | Issues | Counts | { kind: 'text'; text: string }

export async function readIssues(jql: string, { columns, rows }: Pick<Config, 'columns' | 'rows'>, signal: AbortSignal, read = sharedReads()): Promise<Issues> {
  const issues = await read(['issues', jql, columns, rows], async () => check(await api.POST('/rest/api/3/search/jql', {
    signal, body: { jql, fields: ['summary', 'security', ...columns], maxResults: rows },
  })).issues ?? [])
  const total = await read(['total', jql], async () => check(await api.POST('/rest/api/3/search/approximate-count', { signal, body: { jql } })).count ?? 0)
  const fields = columns.some((c) => c.startsWith('customfield_')) ? await readFields() : []
  return { kind: 'issues', jql, columns, fields, issues, total }
}

async function readFilter(id: string, signal: AbortSignal) {
  const { name = '', jql } = check(await api.GET('/rest/api/3/filter/{id}', { signal, params: { path: { id: Number(id) } } }))
  // The query is missing if it names something that this person can't see.
  if (jql === undefined) throw new Stop('refused')
  return { filter: { id, name }, jql }
}

async function readAll(dashboard: number, gadget: Gadget, signal: AbortSignal, read: Read): Promise<Content> {
  if (!canShow(gadget.moduleKey)) throw new Stop('later')
  const config = await readSettings(dashboard, gadget.id, signal)
  const filterFor = (id: string) => read(['filter', id], () => readFilter(id, signal))
  switch (gadget.moduleKey) {
    case 'gidora:status-history':
    case 'gidora:velocity':
    case 'gidora:sprint-burndown':
    case 'gidora:created-finished':
      return readReport(gadget.moduleKey, config, signal, read)
    case 'gidora:my-issues': return readIssues(myOpenIssues, config, signal, read)
    case 'gidora:filter-results': {
      if (!config.filterId) throw new Stop('unset')
      const { filter, jql } = await filterFor(config.filterId)
      return { ...await readIssues(jql, config, signal, read), filter }
    }
    case 'gidora:field-counts': {
      const filter = config.filterId ? (await filterFor(config.filterId)).filter : undefined
      const counts = await read(['counts', filter?.id, config.field, config.values], async () => {
        const answer = await api.POST('/rest/gidora/1/issue-counts', { signal, body: { field: config.field, maxValues: config.values, ...(filter && { filterId: filter.id }) } })
        // A field that was deleted, or that the API named wrongly.
        if ((answer.error as Schemas['ErrorCollection'] | undefined)?.errors?.field) throw new Stop('unset')
        return check(answer)
      })
      return { kind: 'counts', field: config.field, counts, fields: config.field.startsWith('cf[') ? await readFields() : [], filter }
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

export const readContent = (dashboard: number, gadget: Gadget, signal: AbortSignal, read: Read) => attempt(readAll(dashboard, gadget, signal, read))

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
