import type { Schemas } from '../api/client'

export const fields = ['project', 'type', 'status', 'assignee', 'attachments'] as const
export type Controls = Record<(typeof fields)[number] | 'text', string>

export function controls(tree: Schemas['JqlQuery']): Controls | undefined {
  const values: Controls = { project: '', type: '', status: '', assignee: '', attachments: '', text: '' }
  function read(node: Schemas['JqlQueryClause']): boolean {
    if ('clauses' in node) return node.operator === 'and' && node.clauses.every(read)
    if (!('operand' in node)) return false
    const key = node.field.name as keyof Controls
    if (!Object.hasOwn(values, key) || values[key]) return false
    const op = node.operand
    if (key === 'attachments') {
      if (!('keyword' in op) || (node.operator !== 'is' && node.operator !== 'is not')) return false
      values.attachments = node.operator === 'is' ? 'empty' : 'present'
    } else if (key === 'assignee' && (node.operator === 'is' || node.operator === '=') && 'keyword' in op) values.assignee = 'empty'
    else if (key === 'assignee' && node.operator === '=' && 'function' in op && op.function === 'currentUser') values.assignee = 'me'
    else if (node.operator === (key === 'text' ? '~' : '=') && 'value' in op && op.value) {
      values[key] = key === 'assignee' ? '=' + op.value : op.value
    } else return false
    return true
  }
  return !tree.where || read(tree.where) ? values : undefined
}

export function quote(value: string) {
  return '"' + value.replace(/["\\]/g, '\\$&') + '"'
}

export function query(values: Controls, order?: Schemas['JqlQueryOrderByClause']) {
  const parts: string[] = []
  for (const key of fields) {
    const value = values[key]
    if (!value) continue
    if (key === 'attachments') parts.push(value === 'empty' ? 'attachments IS EMPTY' : 'attachments IS NOT EMPTY')
    else if (key !== 'assignee') parts.push(key + ' = ' + quote(value))
    else if (value === 'me') parts.push('assignee = currentUser()')
    else if (value === 'empty') parts.push('assignee IS EMPTY')
    else parts.push('assignee = ' + quote(value.slice(1)))
  }
  if (values.text) parts.push('text ~ ' + quote(values.text))
  const sort = order?.fields.map((s) => s.field.name + ' ' + (s.direction ?? 'asc').toUpperCase())
  return [parts.join(' AND '), sort && 'ORDER BY ' + sort.join(', ')].filter(Boolean).join(' ')
}

export function customKeys(tree: Schemas['JqlQuery']) {
  const keys = new Set<string>()
  function add(name: string) {
    const match = /^cf\[(\d+)\]$/.exec(name)
    if (match && keys.size < 5) keys.add('customfield_' + match[1])
  }
  function visit(node: Schemas['JqlQueryClause']) {
    if ('clauses' in node) node.clauses.forEach(visit)
    else if ('field' in node) add(node.field.name)
  }
  if (tree.where) visit(tree.where)
  tree.orderBy?.fields.forEach(s => add(s.field.name))
  return [...keys]
}

export function sorted(jql: string, order: Schemas['JqlQuery']['orderBy'], field: string) {
  // A quoted field name in the sort can itself contain ORDER BY.
  const start = order && Array.from(jql.matchAll(/"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\border\s+by\b/gis))
    .find(m => /^order/i.test(m[0]))?.index
  const first = order?.fields[0]
  const desc = first?.field.name === field && first.direction !== 'desc'
  return (jql.slice(0, start).trimEnd() + ' ORDER BY ' + field + (desc ? ' DESC' : ' ASC')).trimStart()
}
