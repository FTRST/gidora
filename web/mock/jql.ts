import type { MockIssue, State } from './data.ts'
import { issueTypes, priorities, statuses } from './data.ts'

// Simple clauses joined by AND and a single sort field.
export function mockSearch(state: State, jql: string): MockIssue[] | undefined {
  const order = /\border\s+by\s+(\w+)(?:\s+(asc|desc))?\s*$/i.exec(jql)
  const where = jql.slice(0, order?.index).trim()
  const sort = order?.[1]?.toLowerCase() ?? 'created'
  if (!Object.hasOwn(fields, sort)) return undefined
  const by = fields[sort as keyof typeof fields]
  const direction = !order || order[2]?.toLowerCase() === 'desc' ? -1 : 1
  const tests: ((issue: MockIssue) => boolean)[] = []
  for (const clause of where.split(/\s+and\s+/i).filter(Boolean)) {
    const m = /^(\w+)\s*(=|!=|~|in|is\s+not|is)\s*(.+)$/is.exec(clause.trim())
    if (!m) return undefined
    const [, field, operator, right] = m as unknown as [string, string, string, string]
    const wanted = (operator.toLowerCase() === 'in' ? right.replace(/^\(|\)$/g, '').split(',') : [right]).map((v) =>
      v.trim().replace(/^(["'])(.*)\1$/, '$2').toLowerCase(),
    )
    if (!Object.hasOwn(fields, field.toLowerCase())) return undefined
    const values = fields[field.toLowerCase() as keyof typeof fields]
    tests.push((issue) => {
      const actual = values(state, issue).map((v) => v.toLowerCase())
      if (operator === '~') {
        const words = actual.join(' ').split(/[\s,.!?():;/"]+/)
        return wanted.every((w) => w.split(/\s+/).every((word) => words.includes(word)))
      }
      const hit = actual.some((a) => wanted.some((w) => a === (w === 'currentuser()' ? state.me : w)))
      if (operator === '!=' || /^is\s+not$/i.test(operator)) return !hit && actual[0] !== 'empty'
      return hit
    })
  }
  const found = state.issues.filter((issue) => tests.every((test) => test(issue)))
  return found.sort((a, b) => {
    const x = by(state, a)[0]
    const y = by(state, b)[0]
    if (x !== y && (!x || !y || x === 'empty' || y === 'empty')) return !x || x === 'empty' ? 1 : -1
    const sign = sort === 'priority' ? -direction : direction
    return sign * (x ?? '').localeCompare(y ?? '', undefined, { numeric: true }) || Number(b.id) - Number(a.id)
  })
}

const named = (list: { id: string; name: string }[], id: string) => [id, ...list.filter((x) => x.id === id).map((x) => x.name)]
type Values = (state: State, issue: MockIssue) => string[]
const project: Values = (state, i) => state.projects.filter((p) => p.id === i.projectId).flatMap((p) => [p.id, p.key, p.name, ...(p.formerKeys ?? [])])
const type: Values = (_, i) => named(issueTypes, i.typeId)
function plain(node: Record<string, unknown>): string {
  if (node.type === 'text') return String(node.text)
  return Array.isArray(node.content) ? node.content.map(plain).join('') + ' ' : ''
}
const text: Values = (_, i) => [i.summary, ...(i.description?.content.map(plain) ?? [])]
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
  created: ((_, i) => [i.created]) as Values,
  updated: ((_, i) => [i.updated]) as Values,
  duedate: ((_, i) => (i.duedate ? [i.duedate] : [])) as Values,
  summary: ((_, i) => [i.summary]) as Values,
  text,
}
