import type { components } from '../src/api/schema'
import { notInMoves } from './actions.ts'
import { can } from './permissions.ts'
import { seesIssue, type MockIssue, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { MockField, MockOption } from './fields.ts'
import type { Handlers } from './handlers.ts'

// Where a field exists, as internal/fields/contexts.go in the server.
export interface MockContext {
  id: string
  detached?: boolean
  name?: string // the name of the field, without one
  description?: string
  projects: string[] | null // null for all without a context of their own
  types: string[] // empty for all
  value: string // the default, as in actions of workflows
}

/** What counts in a project, if the field exists there. Without a type, any will do. */
export function contextFor(f: MockField, project: string, type?: string) {
  const id = f.lists?.projects.get(project)
  if (id) {
    const item = f.lists!.lists.find(l => l.id === id)?.items.get(f.id)
    if (!item || type && item.types.length && !item.types.includes(type)) return
    const c = f.contexts.find(c => c.id === item.context)
    return c && { ...c, types: item.types }
  }
  const found = f.contexts.find((c) => c.projects?.includes(project)) ?? f.contexts.find((c) => !c.projects)
  return found && (type === undefined || !found.types.length || found.types.includes(type)) ? found : undefined
}
export const existsFor = (f: MockField, issue: MockIssue) => !!contextFor(f, issue.projectId, issue.typeId)
export const optionsOf = (f: MockField, c: MockContext) => f.options.filter((o) => o.context === c.id)

/** Whether someone may know a choice: from a project or from an issue. */
export function knowsOption(state: State, f: MockField, o: MockOption, offered = false) {
  const c = f.contexts.find((x) => x.id === o.context)
  const shared = !!c && (!c.projects || f.lists?.lists.some(l => l.items.get(f.id)?.context === c.id &&
    state.projects.some(p => f.lists?.projects.get(p.id) === l.id && can(state, 'BROWSE_PROJECTS', p.id))) || state.admins.has(state.me) || c.projects.some((id) => state.projects.some((p) => p.id === id) && can(state, 'BROWSE_PROJECTS', id)))
  return (shared && !(offered && o.disabled)) || state.issues.some((i) => i.custom?.[f.id]?.includes(o.id) && existsFor(f, i) && seesIssue(state, i))
}

type S = components['schemas']
type Tools = {
  field: (state: State, id?: string) => MockField
  page: <T>(query: URLSearchParams, all: T[]) => { values: T[]; startAt: number; maxResults: number; total: number; isLast: boolean }
  check: (f: MockField, c: MockContext, text: string) => boolean
}
const kinds: Record<string, [kind: string, value: string]> = {
  textfield: ['textfield', 'text'], textarea: ['textarea', 'text'], float: ['float', 'number'], datepicker: ['datepicker', 'date'],
  datetime: ['datetimepicker', 'dateTime'], select: ['option.single', 'optionId'], multiselect: ['option.multiple', 'optionIds'],
}
const bad = (key: string, message: string) => new ApiError(400, '', { [key]: message })

export function contextHandlers({ field, page, check }: Tools) {
  const live = (state: State, c: MockContext) => c.projects?.filter((id) => state.projects.some((p) => p.id === id))
  const nameOf = (f: MockField, c: MockContext) => c.name ?? f.name
  function find(state: State, params: Record<string, string>) {
    const f = field(state, params.fieldId)
    const c = f.contexts.find((x) => x.id === params.contextId)
    if (!c) throw notFound('The context')
    return { f, c }
  }
  function known(ids: string[] = [], all: { id: string }[], what: string, key: string) {
    if (new Set(ids).size !== ids.length) throw bad(key, 'Name each one once.')
    if (ids.some((id) => !all.some((x) => x.id === id))) throw notFound(what)
    return ids
  }
  const projects = (state: State, ids?: string[]) => known(ids, state.projects, 'A project', 'projectIds')
  const types = (state: State, ids?: string[]) => known(ids, state.types, 'An issue type', 'issueTypeIds').toSorted()
  /** Puts a new or changed context in its place, if it fits. */
  function save(f: MockField, c: MockContext) {
    if (c.projects?.length && (c.projects.some(p => f.lists?.projects.has(p)) || f.lists?.lists.some(l => l.items.get(f.id)?.context === c.id))) throw new ApiError(409)
    const name = nameOf(f, c).trim()
    const others = f.contexts.filter((x) => x.id !== c.id)
    if (!c.projects && others.some(x => x.detached)) throw new ApiError(409)
    if (!c.projects || c.projects.length) delete c.detached
    if (!name || [...name].length > 255 || others.some((x) => nameOf(f, x).toLowerCase() === name.toLowerCase())) throw bad('name', 'Choose another name.')
    if (!c.projects && others.some((x) => !x.projects)) throw bad('projectIds', 'Another context is for all projects already.')
    if (others.some((x) => x.projects?.some((id) => c.projects?.includes(id)))) throw bad('projectIds', 'A project can be in one context of a field.')
    c.name = name === f.name ? undefined : name
    const at = f.contexts.findIndex((x) => x.id === c.id)
    if (at < 0) f.contexts.push(c)
    else f.contexts[at] = c
  }
  function change(state: State, params: Record<string, string>, edit: (c: MockContext, f: MockField) => Partial<MockContext>) {
    const { f, c } = find(state, params)
    save(f, { ...c, ...edit(c, f) })
    return undefined
  }
  const wanted = (query: URLSearchParams, c: MockContext) => !query.has('contextId') || query.getAll('contextId').includes(c.id)
  const settings = (state: State, f: MockField, c: MockContext): S['FieldSettings'] =>
    ({ id: c.id, name: nameOf(f, c), projectIds: live(state, c) ?? null, issueTypeIds: c.types, defaultValue: c.value })
  function read(state: State, f: MockField, c: MockContext, body: S['FieldSettings']): MockContext {
    const hidden = c.projects?.filter((id) => !state.projects.some((p) => p.id === id)) ?? []
    const ids = body.projectIds && [...projects(state, body.projectIds), ...hidden]
    if (ids && !ids.length) throw bad('projectIds', 'Name at least one project.')
    const next = { ...c, name: body.name, projects: ids, types: types(state, body.issueTypeIds) }
    if (body.defaultValue !== c.value && !check(f, next, body.defaultValue)) throw bad('defaultValue', 'Enter a valid value for this field.')
    return { ...next, value: body.defaultValue.trim() && body.defaultValue }
  }

  return {
    getContextsForField: ({ state, params, query }) => {
      const f = field(state, params.fieldId)
      const is = (key: string, value: boolean) => !query.has(key) || query.get(key) === String(value)
      return page(query, f.contexts.filter((c) => wanted(query, c) && is('isGlobalContext', !c.projects) && is('isAnyIssueType', !c.types.length)).map((c) =>
        ({ id: c.id, name: nameOf(f, c), description: c.description ?? f.description, isGlobalContext: !c.projects, isAnyIssueType: !c.types.length })))
    },
    createCustomFieldContext: ({ state, params, body }) => {
      const f = field(state, params.fieldId)
      const ids = projects(state, body.projectIds)
      const c = { id: '', name: body.name, description: body.description ?? '', projects: ids.length ? ids : null, types: types(state, body.issueTypeIds), value: '' }
      save(f, { ...c, id: String(state.nextField) })
      return { id: String(state.nextField++), name: body.name.trim(), description: c.description, projectIds: ids, issueTypeIds: c.types }
    },
    updateCustomFieldContext: ({ state, params, body }) => change(state, params, (c) => ({ name: body.name ?? c.name, description: body.description ?? c.description })),
    deleteCustomFieldContext: ({ state, params }) => {
      const { f, c } = find(state, params)
      if (f.lists?.lists.some(l => l.items.get(f.id)?.context === c.id)) throw new ApiError(409)
      if (f.contexts.length === 1) throw new ApiError(400, 'This is the only context. Move the field to the trash instead.')
      for (const o of optionsOf(f, c)) notInMoves(state, f.id, o.id)
      const used = (o: MockOption) => [...state.issues, ...state.trash.flatMap((x) => x.issues)].some((i) => i.custom?.[f.id]?.includes(o.id))
      f.options = f.options.filter((o) => o.context !== c.id || used(o)).map((o) => o.context === c.id ? { ...o, context: null } : o)
      f.contexts = f.contexts.filter((x) => x !== c)
      return undefined
    },
    assignProjectsToCustomFieldContext: ({ state, params, body }) => change(state, params, (c) => {
      const ids = projects(state, body.projectIds)
      if (!ids.length || ids.some((id) => c.projects?.includes(id))) throw bad('projectIds', 'Name projects that are not in this context yet.')
      return { projects: [...c.projects ?? [], ...ids] }
    }),
    removeCustomFieldContextFromProjects: ({ state, params, body }) => change(state, params, (c) => {
      const ids = projects(state, body.projectIds)
      if (!ids.length || ids.some((id) => !c.projects?.includes(id))) throw bad('projectIds', 'Name projects of this context.')
      const rest = c.projects!.filter((id) => !ids.includes(id))
      return { projects: rest.length ? rest : null }
    }),
    addIssueTypesToContext: ({ state, params, body }) => change(state, params, (c) => {
      const ids = types(state, body.issueTypeIds as string[] | undefined)
      if (!!body.isAnyIssueType === !!ids.length || (body.isAnyIssueType ? !c.types.length : ids.some((id) => c.types.includes(id)))) throw bad('issueTypeIds', 'Name issue types that are not in this context yet.')
      return { types: body.isAnyIssueType ? [] : [...c.types, ...ids].sort() }
    }),
    removeIssueTypesFromContext: ({ state, params, body }) => change(state, params, (c) => {
      const ids = types(state, body.issueTypeIds)
      if (!ids.length || ids.some((id) => !c.types.includes(id))) throw bad('issueTypeIds', 'Name issue types of this context.')
      return { types: c.types.filter((id) => !ids.includes(id)) }
    }),
    getProjectContextMapping: ({ state, params, query }) => page(query, field(state, params.fieldId).contexts.filter((c) => wanted(query, c))
      .flatMap((c): S['CustomFieldContextProjectMapping'][] => live(state, c)?.map((projectId) => ({ contextId: c.id, projectId })) ?? [{ contextId: c.id, isGlobalContext: true }])),
    getIssueTypeMappingsForContexts: ({ state, params, query }) => page(query, field(state, params.fieldId).contexts.filter((c) => wanted(query, c))
      .flatMap((c): S['IssueTypeToContextMapping'][] => c.types.length ? c.types.map((issueTypeId) => ({ contextId: c.id, issueTypeId })) : [{ contextId: c.id, isAnyIssueType: true }])),
    getCustomFieldContextsForProjectsAndIssueTypes: ({ state, params, query, body }) => {
      const f = field(state, params.fieldId)
      const mappings = body.mappings ?? []
      if (new Set(mappings.map((m) => m.projectId + ' ' + m.issueTypeId)).size !== mappings.length) throw bad('mappings', 'Name each project and issue type once.')
      return page(query, mappings.map(({ projectId = '', issueTypeId = '' }) => {
        projects(state, [projectId])
        types(state, [issueTypeId])
        // The specification has no null here, but its description does.
        return { projectId, issueTypeId, contextId: (contextFor(f, projectId, issueTypeId)?.id ?? null) as string }
      }))
    },
    getContextDefaultValues: ({ state, params, query }) => {
      const f = field(state, params.fieldId)
      const names = kinds[f.kind]
      if (!names) throw new ApiError(400, 'Fields of this type have no default value.')
      const value = (text: string) => f.kind === 'float' ? Number(text) : f.kind === 'multiselect' ? text.split(',') : text
      return page(query, f.contexts.filter((c) => wanted(query, c)).map((c) => ({
        contextId: Number(c.id),
        defaultValues: [{ isAnyIssueType: true, value: (c.value ? { type: names[0], [names[1]]: value(c.value) } : null) as S['IssueTypeDefaultValue']['value'] }],
      })))
    },
    setContextDefaultValues: ({ state, params, body }) => {
      const f = field(state, params.fieldId)
      const names = kinds[f.kind]
      if (!names) throw new ApiError(400, 'Fields of this type have no default value.')
      const next = body.contexts.map(({ contextId, defaultValues: [set, ...more] }) => {
        const { c } = find(state, { fieldId: f.id, contextId: String(contextId) })
        const value = set?.value as Record<string, unknown> | null | undefined
        if (!set?.isAnyIssueType || more.length || value === undefined || (value && value.type !== names[0])) throw bad('defaultValue', 'Set one value for all issue types.')
        const text = value ? String(value[names[1]]) : ''
        if (!check(f, c, text)) throw bad('defaultValue', 'Enter a valid value for this field.')
        return { c, text }
      })
      for (const { c, text } of next) c.value = text
      return undefined
    },

    getFieldSettings: ({ state, params }) => {
      const f = field(state, params.fieldId)
      return f.contexts.map((c) => settings(state, f, c))
    },
    addFieldSettings: ({ state, params, body }) => {
      const f = field(state, params.fieldId)
      const c = read(state, f, { id: String(state.nextField), projects: [], types: [], value: '' }, body)
      save(f, c)
      state.nextField++
      return settings(state, f, c)
    },
    changeFieldSettings: ({ state, params, body }) => change(state, params, (c, f) => read(state, f, c, body)),
  } satisfies Partial<Handlers>
}
