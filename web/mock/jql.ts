import type { Schemas } from '../src/api/client'
import type { MockIssue, State } from './data.ts'
import { canWatch, visibleUsers, watcherIds, categoryOf, issueTypes, priorities, statuses } from './data.ts'
import { ApiError } from './errors.ts'

type Clause = Schemas['JqlQueryClause']
type Operand = Schemas['JqlQueryUnitaryOperand']

const people = ['assignee', 'reporter', 'watcher']
function personId(state: State, value: string) {
  const visible = new Set(visibleUsers(state).map((u) => u.accountId))
  for (const i of state.issues) {
    if (!canWatch(state, i.projectId, state.me)) continue
    visible.add(i.reporter)
    if (i.assignee) visible.add(i.assignee)
  }
  const users = state.users.filter((u) => visible.has(u.accountId)).sort((a, b) => a.accountId.localeCompare(b.accountId))
  const same = (s: string) => s.toLowerCase() === value.toLowerCase()
  return users.find((u) => u.accountId === value)?.accountId ?? users.find((u) => same(u.displayName))?.accountId ??
    users.find((u) => (state.me === u.accountId || state.admins.has(state.me)) && same(u.emailAddress))?.accountId
}

// The mock needs the same tree for the parse response and for matching issues.
export function parse(jql: string, state?: State): Schemas['JqlQuery'] {
  if ([...jql].length > 10000) throw new ApiError(400, 'line 1, column 10001: Query too long.')
  const tokens = Array.from(jql.matchAll(/"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[^\s!~=><&|(),"'\\]+|&&|\|\||!=|!~|>=|<=|\S/gu))
  let at = 0
  function invalid(): never {
    const before = jql.slice(0, tokens[at]?.index)
    const lines = before.split('\n')
    throw new ApiError(400, `line ${lines.length}, column ${[...lines.at(-1)!].length + 1}: Invalid query.`)
  }
  const peek = () => tokens[at]?.[0].toLowerCase()
  function accept(s: string) {
    if (peek() !== s) return false
    at++
    return true
  }
  function literal() {
    const token = tokens[at++]?.[0] ?? invalid()
    if (/^["']/.test(token) && token.length > 1) return token.slice(1, -1).replace(/\\(.)/gs, '$1')
    if (/^[!~=><&|(),"'\\]/.test(token)) invalid()
    return token
  }
  function field() {
    const raw = literal().toLowerCase()
    const key = ['issuekey', 'issue', 'id'].includes(raw) ? 'key' : raw === 'due' ? 'duedate' : raw === 'statuscategory' ? 'statusCategory' : raw
    if (!Object.hasOwn(fields, key)) invalid()
    return { name: key === 'issuetype' ? 'type' : key }
  }
  function operand(field: string): Operand {
    if (accept('currentuser')) {
      if (!people.includes(field) || !accept('(') || !accept(')')) invalid()
      return { function: 'currentUser', arguments: [] }
    }
    if (/^(and|or|not|order|by|asc|desc|in|is|was|changed|empty|null)$/i.test(peek() ?? '')) invalid()
    const raw = peek() ?? ''
    if (!/^["']/.test(raw) && /[;[\]{}?*%#$^]/.test(raw)) invalid()
    const value = literal()
    if (['created', 'updated', 'duedate'].includes(field) && !/^[+-]?\d+[wdhm]$/.test(value)) {
      const date = value.replaceAll('/', '-')
      if (!/^\d{4}-\d\d-\d\d( [01]\d:[0-5]\d| 2[0-3]:[0-5]\d)?$/.test(date)) invalid()
      const day = date.slice(0, 10)
      if (!Number.isFinite(Date.parse(day)) || !new Date(day).toISOString().startsWith(day)) invalid()
    }
    if (state) {
      const equal = (v: string) => v.toLowerCase() === value.toLowerCase()
      if (field === 'project' && !state.projects.some((p) => canWatch(state, p.id, state.me) && [p.id, p.name, p.key, ...(p.formerKeys ?? [])].some(equal))) invalid()
      if (field === 'key' && !state.issues.some((i) => canWatch(state, i.projectId, state.me) && (equal(i.key) || equal(i.id)))) invalid()
      if (people.includes(field) && !personId(state, value)) invalid()
      const choices = field === 'type' ? issueTypes : field === 'status' ? state?.statuses ?? statuses : field === 'priority' ? priorities : undefined
      if (choices && !choices.some((c) => equal(c.id) || equal(c.name))) invalid()
    }
    return { value }
  }
  function term(depth: number): Clause {
    if (depth > 50) invalid()
    if (accept('not') || accept('!')) return { operator: 'not', clauses: [term(depth + 1)] }
    if (accept('(')) {
      const child = expression(depth + 1)
      if (!accept(')')) invalid()
      return child
    }
    const f = field()
    const nullable = ['priority', 'resolution', 'assignee', 'reporter', 'watcher', 'labels', 'duedate', 'description'].includes(f.name)
    const words = ['text', 'summary', 'description'].includes(f.name)
    if (accept('is')) {
      if (!nullable) invalid()
      const operator = accept('not') ? 'is not' : 'is'
      if (!accept('empty') && !accept('null')) invalid()
      return { field: f, operator, operand: { keyword: 'empty' } }
    }
    const negative = accept('not')
    if (accept('in')) {
      if (words) invalid()
      if (!accept('(')) invalid()
      const values = [operand(f.name)]
      while (accept(',')) {
        if (values.length >= 1000) invalid()
        values.push(operand(f.name))
      }
      if (!accept(')')) invalid()
      return { field: f, operator: negative ? 'not in' : 'in', operand: { values } }
    }
    const op = peek()
    if (negative || !op || !['=', '!=', '~', '!~', '>', '<', '>=', '<='].includes(op)) invalid()
    if (words !== op.includes('~')) invalid()
    if (/[<>]/.test(op) && !['key', 'priority', 'created', 'updated', 'duedate'].includes(f.name)) invalid()
    at++
    const value = nullable && (op === '=' || op === '!=') && (accept('empty') || accept('null'))
      ? { keyword: 'empty' as const } : operand(f.name)
    return { field: f, operator: (op === '!~' ? '~=' : op) as Schemas['FieldValueClause']['operator'], operand: value }
  }
  function expression(depth: number): Clause {
    const groups: Clause[] = []
    do {
      const clauses = [term(depth)]
      while (accept('and') || accept('&&')) clauses.push(term(depth))
      groups.push(clauses.length === 1 ? clauses[0]! : { operator: 'and', clauses })
    } while (accept('or') || accept('||'))
    return groups.length === 1 ? groups[0]! : { operator: 'or', clauses: groups }
  }
  const tree: Schemas['JqlQuery'] = {}
  if (peek() && peek() !== 'order') tree.where = expression(0)
  if (accept('order')) {
    if (!accept('by')) invalid()
    tree.orderBy = { fields: [] }
    do {
      const f = field()
      if (f.name === 'text') invalid()
      const desc = accept('desc')
      if (!desc) accept('asc')
      tree.orderBy.fields.push({ field: f, direction: desc ? 'desc' : 'asc' })
    } while (accept(','))
  }
  if (peek()) invalid()
  return tree
}

export function mockSearch(state: State, jql: string): MockIssue[] {
  const tree = parse(jql, state)
  const ids = new Map<string, string>()
  const read = (field: string, i: MockIssue) => fields[field as keyof typeof fields](state, i).map((v) => v.toLowerCase())
  function matches(i: MockIssue, node: Clause): boolean {
    const op = node.operator
    if ('clauses' in node) {
      if (op === 'not') return !matches(i, node.clauses[0]!)
      return op === 'or' ? node.clauses.some((c) => matches(i, c)) : node.clauses.every((c) => matches(i, c))
    }
    if (!('operand' in node)) return false
    const actual = read(node.field.name, i)
    const values = 'values' in node.operand ? node.operand.values : [node.operand]
    const wanted = values.map((v) => {
      if ('function' in v) return state.me
      if (!('value' in v)) return 'empty'
      if (!people.includes(node.field.name)) return v.value.toLowerCase()
      if (!ids.has(v.value)) ids.set(v.value, personId(state, v.value)!)
      return ids.get(v.value)!
    })
    if (op === '~' || op === '~=') {
      const split = (text: string) => text.split(/[\s,.!?():;/"]+/).filter(Boolean)
      const words = split(actual.join(' '))
      const search = split(wanted[0]!)
      return !!search.length && search.every((word) => words.includes(word)) === (op === '~')
    }
    if ('keyword' in node.operand) return (!actual.length || actual[0] === 'empty') === (op === 'is' || op === '=')
    const hit = actual.some((a) => wanted.includes(a))
    if (op === '!=' || op === 'not in') return !hit && actual.length > 0 && actual[0] !== 'empty'
    if (op === '>' || op === '>=' || op === '<' || op === '<=') {
      const cmp = (actual[0] ?? '').localeCompare(wanted[0]!, undefined, { numeric: true })
      return cmp === 0 ? op.endsWith('=') : op.startsWith('>') === (cmp > 0)
    }
    return hit
  }
  const found = state.issues.filter((i) => canWatch(state, i.projectId, state.me) && (!tree.where || matches(i, tree.where)))
  return found.sort((a, b) => {
    for (const { field, direction } of tree.orderBy?.fields ?? [{ field: { name: 'created' }, direction: 'desc' }]) {
      const sortValue = (i: MockIssue) => field.name === 'watcher' ? watcherIds(state, i).join(',') : read(field.name, i)[0]
      const x = sortValue(a), y = sortValue(b)
      if (x === y) continue
      if (!x || !y || x === 'empty' || y === 'empty') return !x || x === 'empty' ? 1 : -1
      const sign = (field.name === 'priority') === (direction === 'desc') ? 1 : -1
      return sign * x.localeCompare(y, undefined, { numeric: true })
    }
    return Number(b.id) - Number(a.id)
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
  status: ((s, i) => named(s.statuses, i.statusId)) as Values,
  priority: ((_, i) => named(priorities, i.priorityId)) as Values,
  statusCategory: ((s, i) => {
    const c = categoryOf(s, i.statusId)
    return [String(c.id), c.key, c.name]
  }) as Values,
  resolution: ((s, i) => categoryOf(s, i.statusId).key === 'done' ? ['1', 'Done'] : []) as Values,
  description: ((_, i) => i.description ? [i.description.content.map(plain).join('')] : []) as Values,
  assignee: ((_, i) => [i.assignee ?? 'empty']) as Values,
  reporter: ((_, i) => [i.reporter]) as Values,
  watcher: watcherIds,
  labels: ((_, i) => i.labels) as Values,
  key: ((_, i) => [i.key, i.id]) as Values,
  created: ((_, i) => [i.created]) as Values,
  updated: ((_, i) => [i.updated]) as Values,
  duedate: ((_, i) => (i.duedate ? [i.duedate] : [])) as Values,
  summary: ((_, i) => [i.summary]) as Values,
  text,
}
