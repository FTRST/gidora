import type { MockIssue, State } from './data.ts'
import { issueTypes, priorities, statuses } from './data.ts'

/**
 * A small stand-in for search, so the UI has something to talk to until the
 * real parser (Q1) exists. It understands `field = value`, `!=`, `~` and
 * `IN (...)` joined by AND, and ignores ORDER BY. Returns undefined for
 * anything else.
 */
export function mockSearch(state: State, jql: string): MockIssue[] | undefined {
  const where = jql.replace(/\border\s+by\b.*$/is, '').trim()
  if (!where) return state.issues
  const tests: ((issue: MockIssue) => boolean)[] = []
  for (const clause of where.split(/\s+and\s+/i)) {
    const m = /^(\w+)\s*(=|!=|~|in)\s*(.+)$/is.exec(clause.trim())
    if (!m) return undefined
    const [, field, operator, right] = m as unknown as [string, string, string, string]
    const wanted = (operator.toLowerCase() === 'in' ? right.replace(/^\(|\)$/g, '').split(',') : [right]).map((v) =>
      v.trim().replace(/^(["'])(.*)\1$/, '$2').toLowerCase(),
    )
    if (!(field.toLowerCase() in fields)) return undefined
    const values = fields[field.toLowerCase() as keyof typeof fields]
    tests.push((issue) => {
      const actual = values(state, issue).map((v) => v.toLowerCase())
      if (operator === '~') return actual.some((a) => wanted.some((w) => a.includes(w)))
      const hit = actual.some((a) => wanted.some((w) => a === (w === 'currentuser()' ? state.me : w)))
      return operator === '!=' ? !hit : hit
    })
  }
  return state.issues.filter((issue) => tests.every((test) => test(issue)))
}

const named = (list: { id: string; name: string }[], id: string) => [id, ...list.filter((x) => x.id === id).map((x) => x.name)]
type Values = (state: State, issue: MockIssue) => string[]
const project: Values = (state, i) => state.projects.filter((p) => p.id === i.projectId).flatMap((p) => [p.id, p.key, p.name])
const type: Values = (_, i) => named(issueTypes, i.typeId)
const text: Values = (_, i) => [i.summary, JSON.stringify(i.description?.content ?? '')]
const fields = {
  project,
  type,
  issuetype: type,
  status: ((_, i) => named(statuses, i.statusId)) as Values,
  priority: ((_, i) => named(priorities, i.priorityId)) as Values,
  assignee: ((_, i) => (i.assignee ? [i.assignee] : ['empty'])) as Values,
  reporter: ((_, i) => [i.reporter]) as Values,
  labels: ((_, i) => i.labels) as Values,
  key: ((_, i) => [i.key]) as Values,
  summary: ((_, i) => [i.summary]) as Values,
  text,
}
