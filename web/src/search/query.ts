import type { Schemas } from '../api/client'

export const fields = ['project', 'type', 'status', 'assignee'] as const
export type Controls = Record<(typeof fields)[number] | 'text', string>

export function controls(tree: Schemas['JqlQuery']): Controls | undefined {
  const values: Controls = { project: '', type: '', status: '', assignee: '', text: '' }
  function read(node: Schemas['JqlQueryClause']): boolean {
    if ('clauses' in node) return node.operator === 'and' && node.clauses.every(read)
    if (!('operand' in node)) return false
    const key = node.field.name as keyof Controls
    if (!Object.hasOwn(values, key) || values[key]) return false
    const op = node.operand
    if (key === 'assignee' && (node.operator === 'is' || node.operator === '=') && 'keyword' in op) values.assignee = 'empty'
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
    if (key !== 'assignee') parts.push(key + ' = ' + quote(value))
    else if (value === 'me') parts.push('assignee = currentUser()')
    else if (value === 'empty') parts.push('assignee IS EMPTY')
    else parts.push('assignee = ' + quote(value.slice(1)))
  }
  if (values.text) parts.push('text ~ ' + quote(values.text))
  const sort = order?.fields.map((s) => s.field.name + ' ' + (s.direction ?? 'asc').toUpperCase())
  return [parts.join(' AND '), sort && 'ORDER BY ' + sort.join(', ')].filter(Boolean).join(' ')
}

export function sorted(jql: string, order: Schemas['JqlQuery']['orderBy'], field: string) {
  // Only the last ORDER BY can be the real one, and the server tells us if there is one.
  const start = order && Array.from(jql.matchAll(/order\s+by/gi)).at(-1)?.index
  const first = order?.fields[0]
  const desc = first?.field.name === field && first.direction !== 'desc'
  return (jql.slice(0, start).trimEnd() + ' ORDER BY ' + field + (desc ? ' DESC' : ' ASC')).trimStart()
}
