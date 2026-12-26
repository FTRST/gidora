import { api, type Schemas } from '../api/client'

export type Field = Schemas['Field']
export type Choice = Schemas['CustomFieldContextOption']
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

export function fields(trashed: boolean, id?: string) {
  return all<Field>((startAt) => {
    const query = { startAt, maxResults: 100, id: id ? [id] : undefined }
    if (trashed) return api.GET('/rest/api/3/field/search/trashed', { params: { query } })
    return api.GET('/rest/api/3/field/search', { params: { query: { ...query, type: ['custom'] } } })
  })
}

export function failure(status: number) {
  return [400, 404, 409].includes(status) ? 'fields.conflict' : 'issue.saveFailed'
}
