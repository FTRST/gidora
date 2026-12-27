import { api, type Schemas } from '../api/client'
import type { Custom, Draft } from '../issues/customFields'
import type { Option } from '../issues/choices'

export type Mode = Schemas['JiraLabelsField']['bulkEditMultiSelectFieldOption']

export function edits(field: Custom, draft: Draft, value: unknown, mode: Mode): Schemas['JiraIssueFields'] {
  const fieldId = field.key
  const ids = Array.isArray(draft) ? draft.map(o => o.value) : []
  const first = ids[0] ?? ''
  const bulkEditMultiSelectFieldOption = mode
  switch (fieldId) {
    case 'priority': return { priority: { priorityId: first } }
    case 'issuetype': return { issueType: { issueTypeId: first } }
    case 'labels': return { labelsFields: [{ fieldId, bulkEditMultiSelectFieldOption, labels: String(value ?? '').split(/\s+/).filter(Boolean).map(name => ({ name })) }] }
    case 'components': return { multiselectComponents: { fieldId, bulkEditMultiSelectFieldOption, components: ids.map(id => ({ componentId: Number(id) })) } }
  }
  if (fieldId === 'versions' || fieldId === 'fixVersions') return { multipleVersionPickerFields: [{ fieldId, bulkEditMultiSelectFieldOption, versions: ids.map(versionId => ({ versionId })) }] }
  switch (field.kind) {
    case 'datepicker': return { datePickerFields: [{ fieldId, date: value ? { formattedDate: String(value) } : undefined }] }
    case 'datetime': return { dateTimePickerFields: [{ fieldId, dateTime: { formattedDateTime: String(value) } }] }
    case 'textarea': return { richTextFields: [{ fieldId, richText: { adfValue: value as Record<string, unknown> | undefined } }] }
    case 'float': return { clearableNumberFields: [{ fieldId, value: value == null ? undefined : value as number }] }
    case 'userpicker': return { singleSelectClearableUserPickerFields: [{ fieldId, user: first ? { accountId: first } : undefined }] }
    case 'multiuserpicker': return { multipleSelectClearableUserPickerFields: [{ fieldId, users: ids.map(accountId => ({ accountId })) }] }
    case 'select': return { singleSelectFields: [{ fieldId, option: first ? { optionId: Number(first) } : {} }] }
    case 'multiselect': return { multipleSelectFields: [{ fieldId, options: ids.map(id => ({ optionId: Number(id) })) }] }
    default: return { singleLineTextFields: [{ fieldId, text: String(value ?? '') }] }
  }
}

// A transition ID is local to a workflow. Offer it together only when
// it means the same move everywhere.
export async function commonMoves(ids: string[], signal: AbortSignal) {
  const options = new Map<string, Option>()
  let first = true
  for (let n = 0; n < ids.length; n += 100) {
    const batch = ids.slice(n, n + 100)
    const { data } = await api.GET('/rest/api/3/bulk/issues/transition', { signal, params: { query: { issueIdsOrKeys: batch.join(',') } } })
    if (!data?.availableTransitions) throw new Error()
    if (data.availableTransitions.flatMap(g => g.issues ?? []).length !== batch.length) return []
    for (const group of data.availableTransitions) {
      const here = new Set<string>()
      for (const m of group.transitions ?? []) {
        const key = JSON.stringify([m.transitionId, m.transitionName, m.to?.statusId])
        here.add(key)
        if (first) options.set(key, { value: String(m.transitionId), label: m.transitionName ?? m.to?.statusName ?? '' })
      }
      first = false
      for (const key of options.keys()) if (!here.has(key)) options.delete(key)
      if (!options.size) return []
    }
  }
  return [...options.values()]
}
