import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { customFields, partFields, partOptions, type Custom, type PartField } from './customFields'
import { useNames, type Kind } from './names'

export interface Option {
  value: string
  label: string
  /** The priority behind an option, for its colour and drawing. */
  priority?: Schemas['Priority']
}
export interface Lists {
  tabs?: Record<string, string>
  order: string[]
  required: string[]
  custom: Custom[]
  issuetype: Option[]
  /** The IDs of the types for sub-tasks. */
  subtasks: string[]
  /** The type a new issue starts with. */
  usualType: string
  priority: Option[]
  parts: Record<PartField, Option[]>
  resolution: Option[]
  security: Option[]
  defaultLevel: string
  /** The priority a new issue starts with. */
  usual: string
  /** The resolution a finished issue gets when nobody chooses one. */
  usualResolution: string
}
type Named = Schemas['Priority']
type Field = { allowedValues?: unknown[] }

/** Fetches what can be chosen for an issue. Each returns undefined on failure. */
export function useChoices() {
  const { t } = useI18n()
  const name = useNames()
  const option = (kind: Kind, v?: Named | null): Option => ({ value: v?.id ?? '', label: name(kind, v?.name), ...(kind === 'priority' && v ? { priority: v } : {}) })
  const person = (user: Pick<Schemas['User'], 'accountId' | 'displayName'>): Option => ({ value: user.accountId ?? '', label: user.displayName ?? '' })
  const nobody = (): Option => ({ value: '', label: t('issue.nobody') })

  function lists(fields: Schemas['FieldMetadata'][], type: Field | undefined = fields.find(f => f.key === 'issuetype')): Lists {
    const security = fields.find(f => f.key === 'security')
    const defaultLevel = (security?.defaultValue as Named | undefined)?.id ?? (security?.hasDefaultValue ? 'default' : '')
    const levels = (security?.allowedValues ?? []) as Schemas['SecurityLevel'][]
    const priority = fields.find(f => f.key === 'priority')
    const resolution = fields.find(f => f.key === 'resolution')
    const all = (kind: Kind, field?: Field) => ((field?.allowedValues ?? []) as Named[]).map((v) => option(kind, v))
    return {
      tabs: Object.fromEntries(fields.flatMap(f => typeof f.configuration?.tab === 'string' ? [[f.key, f.configuration.tab]] : [])),
      order: fields.map(f => f.key).filter(k => !['project', 'issuetype', 'summary'].includes(k)),
      required: fields.filter(f => f.required).map(f => f.key),
      custom: customFields(fields), issuetype: all('type', type),
      subtasks: ((type?.allowedValues ?? []) as Schemas['IssueTypeDetails'][]).filter(v => v.subtask).map(v => v.id!), priority: all('priority', priority), resolution: all('resolution', resolution),
      parts: Object.fromEntries(partFields.map(key => [key, partOptions(fields.find(f => f.key === key)?.allowedValues as { id: string; name: string }[] | undefined)])) as Lists['parts'],
      security: [...(defaultLevel === 'default' ? [{ value: 'default', label: t('security.default') }] : []), { value: '', label: t('security.open') }, ...levels.map(l => ({ value: l.id!, label: l.name! }))],
      defaultLevel,
      usualType: '',
      usual: (priority?.defaultValue as Named | undefined)?.id ?? '',
      usualResolution: (resolution?.defaultValue as Named | undefined)?.id ?? '',
    }
  }

  async function forIssue(issueIdOrKey: string) {
    try {
      const { data } = await api.GET('/rest/api/3/issue/{issueIdOrKey}/editmeta', { params: { path: { issueIdOrKey } } })
      if (data?.fields) return lists(Object.values(data.fields))
    } catch {
      return
    }
  }

  /** For a new issue in this project. */
  async function forProject(projectIdOrKey: string, showTypes: (types: Option[], usual: string) => string) {
    try {
      const { data } = await api.GET('/rest/api/3/issue/createmeta/{projectIdOrKey}/issuetypes', { params: { path: { projectIdOrKey }, query: { maxResults: 200 } } })
      const types = data?.issueTypes
      if (!types?.[0]?.id) return
      const usualType = String((data as { defaultIssueTypeId?: string }).defaultIssueTypeId ?? types[0].id)
      const issueTypeId = showTypes(types.map(v => option('type', v)), usualType)
      if (!issueTypeId) return
      const fields: Schemas['FieldMetadata'][] = []
      for (;;) {
        const { data: meta } = await api.GET('/rest/api/3/issue/createmeta/{projectIdOrKey}/issuetypes/{issueTypeId}', {
          params: { path: { projectIdOrKey, issueTypeId }, query: { startAt: fields.length, maxResults: 100 } },
        })
        if (!meta?.fields) return
        fields.push(...meta.fields)
        if (!meta.fields.length || fields.length >= (meta.total ?? 0)) return { ...lists(fields, { allowedValues: types }), usualType }
      }
    } catch {
      return
    }
  }

  /** Who an issue can be assigned to. Whoever has it stays in the list, even
   * after leaving the project. */
  async function people(projectIdOrKey: string, current?: Schemas['User'] | null, issueKey?: string) {
    try {
      const options = [nobody(), ...(current ? [person(current)] : [])]
      for (let startAt = 0; ; startAt += 100) {
        const { data } = await api.GET('/rest/api/3/user/assignable/search', { params: { query: { ...(issueKey ? { issueKey } : { project: projectIdOrKey }), startAt, maxResults: 100 } } })
        if (!data) return
        options.push(...data.filter(user => user.accountId !== current?.accountId).map(person))
        if (data.length < 100) return options
      }
    } catch {
      return
    }
  }

  /** Every project the person can create issues in, by name. The values are ids. */
  async function projects() {
    const all: { value: string; label: string; key: string }[] = []
    try {
      for (;;) {
        const { data } = await api.GET('/rest/api/3/project/search', { params: { query: { action: 'create', startAt: all.length, maxResults: 100, orderBy: 'name' } } })
        if (!data?.values) return
        all.push(...data.values.map((p) => ({ value: p.id ?? '', label: `${p.name} (${p.key})`, key: p.key ?? '' })))
        if (data.values.length === 0 || all.length >= (data.total ?? 0)) return all
      }
    } catch {
      return
    }
  }

  async function reporters(current?: Schemas['User'] | null) {
    const options = current ? [person(current)] : []
    try {
      for (let startAt = 0; ; startAt += 100) {
        const { data } = await api.GET('/rest/api/3/users/search', { params: { query: { startAt, maxResults: 100 } } })
        if (!data) return
        options.push(...data.filter(user => user.accountId !== current?.accountId).map(person))
        if (data.length < 100) return options
      }
    } catch {
      return
    }
  }

  return { lists, reporters, option, person, nobody, forIssue, forProject, people, projects }
}
