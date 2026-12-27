import { api, type Schemas } from '../api/client'

export type Field = Schemas['Field']
export type Choice = Schemas['CustomFieldContextOption']
export type Settings = Schemas['FieldSettings']
export const prefix = 'com.atlassian.jira.plugin.system.customfieldtypes:'
export const kind = (field: Field) => field.schema.custom?.slice(prefix.length) ?? ''
export const hasChoices = (field: Field) => kind(field) === 'select' || kind(field) === 'multiselect'
export const valid = (name: string) => !!name.trim() && [...name.trim()].length <= 255 && !name.includes('\0')

export const options = '/rest/api/3/field/{fieldId}/context/{contextId}/option'

type Page<T> = { values?: T[]; isLast?: boolean }
export async function all<T>(read: (startAt: number) => Promise<{ data?: Page<T>; response: Response }>) {
  const items: T[] = []
  for (;;) {
    const { data, response } = await read(items.length)
    if (!data?.values) throw response
    items.push(...data.values)
    if (data.isLast || !data.values.length) return items
  }
}

/** Where a field exists. Each entry has its own choices and default value. */
export async function settingsOf(fieldId: string) {
  const { data, response } = await api.GET('/rest/gidora/1/field/{fieldId}/context', { params: { path: { fieldId } } })
  if (!data) throw response
  return data
}

/** All the choices of a field, for a rule that counts in every project. */
export async function choicesOf(fieldId: string): Promise<Choice[]> {
  const settings = await settingsOf(fieldId)
  const lists = await Promise.all(settings.map(async ({ id, name }) => {
    const found = await choicesIn(fieldId, id!)
    return settings.length > 1 ? found.map((o) => ({ ...o, value: `${o.value} (${name})` })) : found
  }))
  return lists.flat()
}

export function choicesIn(fieldId: string, context: string) {
  const path = { fieldId, contextId: Number(context) }
  return all<Choice>((startAt) => api.GET(options, { params: { path, query: { startAt, maxResults: 100 } } }))
}

export function fields(trashed: boolean, id?: string) {
  return all<Field>((startAt) => {
    const query = { startAt, maxResults: 100, id: id ? [id] : undefined }
    if (trashed) return api.GET('/rest/api/3/field/search/trashed', { params: { query } })
    return api.GET('/rest/api/3/field/search', { params: { query: { ...query, type: ['custom'] } } })
  })
}

/** The workflows with an action that keeps something from being deleted. */
export function inMoves(problem: unknown) {
  const message = (problem as Schemas['ErrorCollection'] | undefined)?.errorMessages?.[0]
  return message?.match(/^First remove the (?:field|choice) from the moves of these workflows: (.*)\.$/s)?.[1] ?? ''
}

export function failure(status: number) {
  return [400, 404, 409].includes(status) ? 'fields.conflict' : 'issue.saveFailed'
}
