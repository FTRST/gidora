import type { components } from '../src/api/schema'
import { priorities, type MockIssue, type State } from './data.ts'
import { existsFor } from './contexts.ts'
import { ApiError, notFound } from './errors.ts'
import { readsQuery, seesFilter } from './filters.ts'
import type { Handlers } from './handlers.ts'
import { catalog, mockSearch } from './jql.ts'

type S = components['schemas']
type Named = { name: string; project?: string }
const quote = (value: string) => '"' + value.replace(/["\\]/g, '\\$&') + '"'

/** The IDs of an issue's values, and what they stand for. */
function reader(state: State, field: string): [string, (i: MockIssue) => string[], (id: string) => Named] | undefined {
  const named = (list: { id: string; name: string }[]) => (id: string) => ({ name: list.find((x) => x.id === id)!.name })
  const person = (id: string) => ({ name: state.users.find((u) => u.accountId === id)!.displayName })
  const part = (list: { id: string; name: string; projectId: string }[]) => (id: string) => {
    const x = list.find((y) => y.id === id)!
    return { name: x.name, project: state.projects.find((p) => p.id === x.projectId)!.key }
  }
  switch (field.toLowerCase()) {
    case 'project': return ['project', (i) => [i.projectId], named(state.projects)]
    case 'type': case 'issuetype': return ['type', (i) => [i.typeId], named(state.types)]
    case 'status': return ['status', (i) => [i.statusId], named(state.statuses)]
    case 'priority': return ['priority', (i) => [i.priorityId], named(priorities)]
    case 'resolution': return ['resolution', (i) => (i.resolutionId ? [i.resolutionId] : []), named(state.resolutions)]
    case 'assignee': return ['assignee', (i) => (i.assignee ? [i.assignee] : []), person]
    case 'reporter': return ['reporter', (i) => [i.reporter], person]
    case 'labels': return ['labels', (i) => i.labels, (name) => ({ name })]
    case 'component': return ['component', (i) => i.components, part(state.components)]
    case 'fixversion': return ['fixVersion', (i) => i.fixVersions, part(state.versions)]
    case 'affectedversion': return ['affectedVersion', (i) => i.versions, part(state.versions)]
  }
  const key = field.replace(/^customfield_(\d+)$/, 'cf[$1]')
  const f = catalog(state).get(key)
  if (!f || !/(select|userpicker)$/.test(f.kind)) return
  return [key, (i) => (existsFor(f, i) ? (i.custom?.[f.id] ?? []).map(String) : []),
    f.kind.endsWith('select') ? (id) => ({ name: f.options.find((o) => o.id === id)!.value }) : person]
}

export const countHandlers = {
  countIssuesByField: ({ state, body }): S['IssueCounts'] => {
    const most = body.maxValues ?? 10
    if (!Number.isInteger(most) || most < 1 || most > 50) throw new ApiError(400, '', { maxValues: 'Use a number from 1 to 50.' })
    if (body.filterId != null && body.jql != null) throw new ApiError(400, '', { jql: 'Give either a filter or a query.' })
    const found = reader(state, body.field)
    if (!found) throw new ApiError(400, '', { field: 'Choose one field with a list of values.' })
    const broken = new ApiError(400, '', { filter: 'The filter names something that was deleted or that you can’t see.' })
    let query = body.jql ?? ''
    if (body.filterId != null) {
      const filter = state.filters.find((f) => f.id === body.filterId)
      if (!filter || !seesFilter(state, filter)) throw notFound('The filter')
      if (!readsQuery(state, filter)) throw broken
      query = filter.jql
    }
    let issues: MockIssue[]
    try {
      issues = mockSearch(state, query)
    } catch (error) {
      throw body.filterId != null && error instanceof ApiError ? broken : error
    }
    const [name, values, describe] = found
    const byValue = new Map<string, number>()
    for (const v of issues.flatMap(values)) byValue.set(v, (byValue.get(v) ?? 0) + 1)
    const all = [...byValue].sort(([a, x], [b, y]) => y - x || (a < b ? -1 : 1))
    const top = all.slice(0, most)
    const rest = new Set(all.slice(most).map(([v]) => v))
    const empty = issues.filter((i) => !values(i).length).length
    return {
      // The server prints the parsed query. Cutting off its order comes close enough.
      total: issues.length, jql: query.replace(/\s*\border\s+by\b(?:[^"']|"[^"]*"|'[^']*')*$/i, ''),
      values: top.map(([v, count]) => ({ ...describe(v), count, jql: `${name} = ${quote(v)}` }))
        .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name)),
      ...(empty && { empty: { count: empty, jql: `${name} IS EMPTY` } }),
      ...(rest.size && { others: { count: issues.filter((i) => values(i).some((v) => rest.has(v))).length, values: rest.size } }),
    }
  },
} satisfies Partial<Handlers>
