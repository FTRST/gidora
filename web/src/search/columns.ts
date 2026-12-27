import type { Schemas } from '../api/client'
import type { Custom } from '../issues/customFields'
import { customKeys } from './query'

/** A field that results can show. `sort` is its name in JQL, for headings that sort. */
export interface Column {
  id: string
  label: string
  sort?: string
  custom?: Custom
}

const always = ['issuekey', 'summary']
/** How many columns fit besides the key and the summary. The server has the same limit. */
export const most = 10
export const isFixed = (id: string) => always.includes(id)
export const extras = (ids: string[]) => ids.filter((id) => !isFixed(id)).length

const builtins: [id: string, message: string, sort?: string][] = [
  ['issuekey', 'search.key', 'key'],
  ['summary', 'issue.summary', 'summary'],
  ['issuetype', 'issue.type', 'type'],
  ['status', 'issue.status', 'status'],
  ['priority', 'issue.priority', 'priority'],
  ['assignee', 'issue.assignee', 'assignee'],
  ['updated', 'issue.updated', 'updated'],
  ['project', 'issue.project'],
  ['reporter', 'issue.reporter'],
  ['created', 'issue.created'],
  ['duedate', 'issue.dueDate'],
  ['labels', 'issue.labels'],
  ['components', 'issue.components'],
  ['versions', 'issue.versions'],
  ['fixVersions', 'issue.fixVersions'],
  ['resolution', 'results.resolution'],
  ['sprint', 'sprint.title'],
  ['closedSprints', 'sprint.closedTitle'],
  ['attachment', 'attachment.title'],
  ['issuelinks', 'links.title'],
  ['parent', 'parent.title'],
  ['subtasks', 'parent.subtasks'],
  ['watches', 'results.watchers'],
  ['timeoriginalestimate', 'work.originalEstimate', 'originalEstimate'],
  ['timeestimate', 'work.remainingEstimate', 'remainingEstimate'],
  ['timespent', 'work.timeSpent', 'timeSpent'],
  ['votes', 'results.votes', 'votes'],
  ['security', 'issue.security'],
  ['description', 'issue.description'],
]

/** Every field that this person can choose, from the server's list of fields. */
export function catalogue(fields: Schemas['FieldDetails'][], t: (key: string) => string) {
  const all = new Map<string, Column>(builtins.map(([id, message, sort]) => [id, { id, label: t(message), sort }]))
  for (const { id, name, schema } of fields) {
    if (!id?.startsWith('customfield_') || !name || !schema?.custom) continue
    const kind = schema.custom.split(':').pop()!
    const sorts = kind !== 'textarea' && !kind.startsWith('multi')
    all.set(id, {
      id, label: name, sort: sorts ? `cf[${id.slice('customfield_'.length)}]` : undefined,
      custom: { key: id, name, kind, options: [] },
    })
  }
  return all
}

/** The columns until someone chooses: the usual ones on this server and the custom fields in the query. */
export const standard = (tree: Schemas['JqlQuery'], usual: string[]) => [...new Set([...usual, ...customKeys(tree)])]

/** Leaves out unknown and repeated fields and those over the limit, and adds
 * the key and the summary where they are missing. */
export function resolve(ids: string[], all: Map<string, Column>) {
  let others = 0
  return [...new Set([...always.filter((id) => !ids.includes(id)), ...ids])]
    .filter((id) => all.has(id) && (isFixed(id) || ++others <= most))
    .map((id) => all.get(id)!)
}

/** Reads the IDs in an address or in the browser's storage. */
export function read(text: unknown) {
  const ids = String(text ?? '').split(',').filter(Boolean)
  return ids.length ? ids : undefined
}

const KEY = 'gidora.columns'
export function lastChoice() {
  try {
    return read(localStorage.getItem(KEY))
  } catch {
    return undefined // storage can be blocked
  }
}
export function rememberChoice(ids?: string[]) {
  try {
    if (ids) localStorage.setItem(KEY, ids.join(','))
    else localStorage.removeItem(KEY)
  } catch {
    // The choice still holds until the page closes.
  }
}
