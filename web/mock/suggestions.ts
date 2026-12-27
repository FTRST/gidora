import type { Schemas } from '../src/api/client'
import { knownLevels, canWatch, isFound, seesIssue, visibleUsers, visibleTypes, visiblePriorities, statusCategories, type State } from './data.ts'
import { visibleComponents } from './components.ts'
import { versionFunctions, visibleVersions } from './versions.ts'
import { ApiError } from './errors.ts'
import { knowsOption } from './contexts.ts'
import { activeFields, type MockField } from './fields.ts'
import { catalog } from './jql.ts'

const equality = ['=', '!=', 'in', 'not in']
const compare = ['<', '<=', '>', '>=']
const empty = ['is', 'is not']
const match = ['~', '!~']
/** Name, field, type and operators. */
const names: [string, string, string, string[]][] = [
  ['affectedVersion', 'affectedVersion', 'version', [...equality, ...empty]],
  ['assignee', 'assignee', 'user', [...equality, ...empty]],
  ['attachments', 'attachments', 'attachment', empty],
  ['component', 'component', 'component', [...equality, ...empty]],
  ['created', 'created', 'datetime', [...equality, ...compare]],
  ['createdDate', 'created', 'datetime', [...equality, ...compare]],
  ['description', 'description', 'string', [...match, ...empty]],
  ['due', 'duedate', 'date', [...equality, ...compare, ...empty]],
  ['duedate', 'duedate', 'date', [...equality, ...compare, ...empty]],
  ['fixVersion', 'fixVersion', 'version', [...equality, ...empty]],
  ['id', 'key', 'issue', [...equality, ...compare]],
  ['issue', 'key', 'issue', [...equality, ...compare]],
  ['issuekey', 'key', 'issue', [...equality, ...compare]],
  ['issuetype', 'type', 'issuetype', equality],
  ['key', 'key', 'issue', [...equality, ...compare]],
  ['labels', 'labels', 'string', [...equality, ...empty]],
  ['level', 'level', 'securitylevel', [...equality, ...empty]],
  ['parent', 'parent', 'parent', [...equality, ...empty]],
  ['priority', 'priority', 'priority', [...equality, ...compare, ...empty]],
  ['project', 'project', 'project', equality],
  ['reporter', 'reporter', 'user', [...equality, ...empty]],
  ['resolution', 'resolution', 'resolution', [...equality, ...empty]],
  ['sprint', 'sprint', 'sprint', [...equality, ...empty]],
  ['status', 'status', 'status', equality],
  ['statusCategory', 'statusCategory', 'statusCategory', equality],
  ['summary', 'summary', 'string', match],
  ['text', 'text', 'string', match],
  ['type', 'type', 'issuetype', equality],
  ['updated', 'updated', 'datetime', [...equality, ...compare]],
  ['updatedDate', 'updated', 'datetime', [...equality, ...compare]],
  ['voter', 'voter', 'user', [...equality, ...empty]],
  ['originalEstimate', 'originalEstimate', 'number', [...equality, ...compare, ...empty]],
  ['remainingEstimate', 'remainingEstimate', 'number', [...equality, ...compare, ...empty]],
  ['timeSpent', 'timeSpent', 'number', [...equality, ...compare]],
  ['worklogAuthor', 'worklogAuthor', 'user', [...equality, ...empty]],
  ['worklogDate', 'worklogDate', 'date', [...equality, ...compare, ...empty]],
  ['votes', 'votes', 'number', [...equality, ...compare]],
  ['watcher', 'watcher', 'user', [...equality, ...empty]],
]
const custom: Record<string, { type: string; operators: string[] }> = {
  textfield: { type: 'string', operators: [...match, ...empty] },
  textarea: { type: 'string', operators: [...match, ...empty] },
  float: { type: 'number', operators: [...equality, ...compare, ...empty] },
  datepicker: { type: 'date', operators: [...equality, ...compare, ...empty] },
  datetime: { type: 'datetime', operators: [...equality, ...compare, ...empty] },
  select: { type: 'option', operators: [...equality, ...empty] },
  multiselect: { type: 'option', operators: [...equality, ...empty] },
  userpicker: { type: 'user', operators: [...equality, ...empty] },
  multiuserpicker: { type: 'user', operators: [...equality, ...empty] },
}
const reserved = ['and', 'or', 'not', 'order', 'by', 'asc', 'desc', 'in', 'is', 'was', 'changed', 'empty', 'null']
const flag = (value: boolean) => (value ? 'true' as const : 'false' as const)

function customName(state: State, f: MockField) {
  const same = activeFields(state).filter((x) => x.name.toLowerCase() === f.name.toLowerCase())
  if (same.length > 1 || names.some(([n]) => n.toLowerCase() === f.name.toLowerCase()) || /^(cf\[\d+\]|customfield_\d+)$|[\r\n]/i.test(f.name)) return `cf[${f.context}]`
  return /^[a-z_]\w*$/i.test(f.name) && !reserved.includes(f.name.toLowerCase()) ? f.name : `"${f.name.replace(/["\\]/g, '\\$&')}"`
}

export function reference(state: State): Schemas['JQLReferenceData'] {
  const functions: [string, string, boolean][] = [['currentUser()', 'user', false], ['membersOf()', 'user', true], ['linkedIssues()', 'issue', true],
    ['openSprints()', 'sprint', true], ['closedSprints()', 'sprint', true], ['futureSprints()', 'sprint', true],
    ...Object.values(versionFunctions).map((f): [string, string, boolean] => [f.name + '()', 'version', f.list])]
  return {
    jqlReservedWords: reserved,
    visibleFieldNames: [
      ...names.map(([name, field, type, operators]) => ({
        value: name, displayName: name, operators, types: [type], searchable: 'true' as const,
        auto: flag(!!values(state, field)), orderable: flag(!['text', 'attachments', 'parent', 'component', 'fixVersion', 'affectedVersion', 'worklogAuthor', 'worklogDate'].includes(field)),
      })),
      ...activeFields(state).sort((a, b) => a.name.toLowerCase().localeCompare(b.name.toLowerCase())).map((f) => ({
        value: customName(state, f), displayName: `${f.name} - cf[${f.context}]`, cfid: `cf[${f.context}]`, searchable: 'true' as const,
        operators: custom[f.kind]!.operators, types: [custom[f.kind]!.type],
        auto: flag(!!values(state, '', f)), orderable: flag(f.kind !== 'textarea' && !f.kind.startsWith('multi')),
      })),
    ],
    visibleFunctionNames: functions.filter(([name]) => name !== 'membersOf()' || state.admins.has(state.me))
      .map(([name, type, list]) => ({ value: name, displayName: name, types: [type], isList: flag(list) })),
  }
}

/** Search is other text that finds the value but isn't shown. */
type Value = { name: string; value: string; search?: string }

/** Gives the ID where the name would find something else. */
function named(list: { id: string; name: string }[]): Value[] {
  const all = list.map(({ id, name }) => ({ name, value: list.some((o) => o.id === name && o.id !== id) ? id : name }))
  return all.filter((x, i) => all.findIndex((y) => y.value.toLowerCase() === x.value.toLowerCase()) === i)
}

function values(state: State, field: string, f?: MockField): Value[] | undefined {
  const issues = state.issues.filter((i) => isFound(state, i))
  if (f?.kind.endsWith('select')) {
    return named(f.options.filter((o) => knowsOption(state, f, o, true)).map((o) => ({ id: o.id, name: o.value })))
  }
  if (f?.kind.endsWith('userpicker') || ['assignee', 'reporter', 'voter', 'watcher', 'worklogAuthor'].includes(field)) {
    const ids = new Set([...visibleUsers(state).map((u) => u.accountId), ...issues.flatMap((i) => [i.reporter, i.assignee])])
    const people = state.users.filter((u) => ids.has(u.accountId)).sort((a, b) => a.displayName.localeCompare(b.displayName))
    return people.map((u) => {
      const shared = people.some((o) => o !== u && (o.displayName.toLowerCase() === u.displayName.toLowerCase() || o.accountId === u.displayName))
      const search = u.accountId === state.me || state.admins.has(state.me) ? u.emailAddress : undefined
      return { name: shared ? `${u.displayName} (${u.accountId})` : u.displayName, value: shared ? u.accountId : u.displayName, search }
    })
  }
  const seen = (id: string) => canWatch(state, id, state.me)
  switch (field) {
    case 'project': return state.projects.filter((p) => seen(p.id) && !p.archived).sort((a, b) => a.name.localeCompare(b.name))
      .map((p) => ({ name: `${p.name} (${p.key})`, value: p.key, search: p.formerKeys?.join(' ') }))
    case 'key':
    case 'parent': return [...issues].sort((a, b) => b.updated.localeCompare(a.updated)).map((i) => ({ name: `${i.key} ${i.summary}`, value: i.key }))
    case 'labels': return [...new Set(issues.flatMap((i) => i.labels))].sort().map((name) => ({ name, value: name }))
    case 'sprint': {
      const order = ['active', 'future', 'closed']
      return named(state.sprints.filter((s) => seen(s.projectId)).sort((a, b) => order.indexOf(a.state) - order.indexOf(b.state) || b.id - a.id)
        .map((s) => ({ id: String(s.id), name: s.name })))
    }
    case 'level': return named([...new Map(state.projects.flatMap((p) => knownLevels(state, p.id)).map((l) => [l.id, l])).values()])
    case 'component': return named(visibleComponents(state))
    case 'fixVersion':
    case 'affectedVersion': {
      const place = (v: { archived: boolean; released: boolean }) => v.archived ? 2 : v.released ? 1 : 0
      const all = visibleVersions(state).map((v, at) => ({ ...v, at: v.released ? -at : at }))
      return named(all.sort((a, b) => place(a) - place(b) || a.at - b.at))
    }
    case 'type': return named(visibleTypes(state))
    case 'status': return named(state.statuses)
    case 'priority': return named(visiblePriorities(state))
    case 'resolution': return named(state.resolutions)
    case 'statusCategory': return statusCategories.map((c) => ({ name: c.name, value: c.name }))
  }
  return undefined
}

const escape = (text: string) => text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')

export function suggestions(state: State, query: URLSearchParams): Schemas['AutoCompleteSuggestions'] {
  const typed = query.get('fieldValue') ?? ''
  const max = query.get('maxResults') ?? '15'
  if (query.has('predicateName') || query.has('predicateValue') || [...typed].length > 255 || typed.includes('\0') || !/^\d+$/.test(max)) throw new ApiError(400, 'Invalid query parameters.')
  const wanted = (query.get('fieldName') ?? '').toLowerCase()
  const builtin = names.find(([n]) => n.toLowerCase() === wanted.replace(/^"(.*)"$/, '$1'))
  const alike = activeFields(state).filter((f) => f.name.toLowerCase() === wanted)
  const own = activeFields(state).find((f) => customName(state, f).toLowerCase() === wanted) ?? catalog(state).get(wanted) ?? (alike.length === 1 ? alike[0] : undefined)
  if (!builtin && !own) throw new ApiError(400, 'fieldName must name one field.')
  const part = typed.toLowerCase()
  const found = (values(state, builtin?.[1] ?? '', builtin ? undefined : own) ?? [])
    .filter((v) => [v.name, v.search ?? ''].some((s) => s.toLowerCase().includes(part)))
  return {
    results: found.slice(0, Math.min(50, Number(max))).map(({ name, value }) => {
      const at = part ? name.toLowerCase().indexOf(part) : -1
      const end = at + part.length
      return { value, displayName: at < 0 ? escape(name) : `${escape(name.slice(0, at))}<b>${escape(name.slice(at, end))}</b>${escape(name.slice(end))}` }
    }),
  }
}
