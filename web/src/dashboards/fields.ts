import { api, type Schemas } from '../api/client'

/** The fields with a list of values, by their name in JQL. */
const builtins: [name: string, message: string][] = [
  ['status', 'issue.status'], ['priority', 'issue.priority'], ['type', 'issue.type'], ['assignee', 'issue.assignee'], ['reporter', 'issue.reporter'],
  ['component', 'issue.components'], ['fixVersion', 'issue.fixVersions'], ['affectedVersion', 'issue.versions'], ['labels', 'issue.labels'],
  ['resolution', 'results.resolution'], ['project', 'issue.project'],
]

export function countable(fields: Schemas['FieldDetails'][], t: (key: string) => string) {
  const custom = fields.flatMap(({ id, name, schema }) => id?.startsWith('customfield_') && /(select|userpicker)$/.test(schema?.custom ?? '')
    ? [{ value: `cf[${id.slice('customfield_'.length)}]`, label: name ?? '' }] : [])
  return [...builtins.map(([value, message]) => ({ value, label: t(message) })), ...custom]
}
/** Fields whose issues can count more than once. */
export const several = (name: string) => ['component', 'fixVersion', 'affectedVersion', 'labels'].includes(name) || name.startsWith('cf[')

/** Every gadget with issues needs the same list, so they share one answer. */
let shared: Promise<Schemas['FieldDetails'][]> | undefined
export function forgetFields() { shared = undefined }
export function readFields() {
  shared ??= api.GET('/rest/api/3/field').then(({ data }) => {
    if (!data) throw new Error()
    return data
  })
  const mine = shared
  mine.catch(() => { if (shared === mine) shared = undefined })
  return mine
}
