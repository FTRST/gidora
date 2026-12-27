import type { components } from '../src/api/schema'
import { custom as sentValue, notInMoves } from './actions.ts'
import { contextFor, contextHandlers, existsFor, knowsOption, optionsOf, type MockContext } from './contexts.ts'
import { visibleField } from './screens.ts'
import { seesIssue } from './data.ts'
import { checkPictures } from './pictures.ts'
import type { Doc, MockChange, MockIssue, State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import type { Views } from './views.ts'

type S = components['schemas']
type Option = S['CustomFieldContextOption']
/** A choice without a context is only on issues that had it. */
export type MockOption = Option & { context: string | null }
export interface MockField {
  lists?: import('./fieldSchemes.ts').FieldLists
  id: string
  name: string
  description: string
  kind: string
  context: string
  trashed: boolean
  contexts: MockContext[]
  options: MockOption[]
}

const prefix = 'com.atlassian.jira.plugin.system.customfieldtypes:'
const types: Record<string, string> = {
  textfield: 'string', textarea: 'string', float: 'number', datepicker: 'date', datetime: 'datetime',
  select: 'option', multiselect: 'option', userpicker: 'user', multiuserpicker: 'user',
}
const multiple = (f: MockField) => f.kind.startsWith('multi')
export const activeFields = (state: State) => state.fields.filter((f) => !f.trashed)
export function details(f: MockField) {
  const type = types[f.kind]!
  const schema = { custom: prefix + f.kind, customId: Number(f.context), ...(multiple(f) ? { type: 'array', items: type } : { type }) }
  return { id: f.id, key: f.id, name: f.name, custom: true, navigable: true, schema }
}
const choice = (api: string, o: Option) => ({ id: o.id, value: o.value, self: api + '/customFieldOption/' + o.id })
export function customMeta(state: State, api: string, project: string, type: string) {
  return activeFields(state).flatMap((f) => {
    const context = contextFor(f, project, type)
    if (!context) return []
    const [value] = render(f, startValue(f, context) ?? [], api, () => undefined)
    return [{
      key: f.id, name: f.name, required: false, operations: ['set'], schema: details(f).schema,
      hasDefaultValue: value !== undefined, defaultValue: value,
      ...(types[f.kind] === 'option' && { allowedValues: optionsOf(f, context).filter((o) => !o.disabled).map((o) => choice(api, o)) }),
    }]
  })
}

/** The default value as an issue keeps it, without disabled choices. */
function startValue(f: MockField, c: MockContext): unknown[] | undefined {
  const offered = optionsOf(f, c).filter((o) => !o.disabled)
  const text = types[f.kind] === 'option' ? c.value.split(',').filter((id) => offered.some((o) => o.id === id)).join(',') : c.value
  const blank = { projectId: '', typeId: '' } as MockIssue
  const everywhere = { ...f, contexts: [{ ...c, projects: null, types: [] }] }
  try {
    setCustom({ fields: [everywhere] } as unknown as State, blank, { [f.id]: sentValue(f.kind, text) }, () => false)
    return blank.custom?.[f.id]
  } catch {
    return
  }
}
/** What a new issue gets in the fields that aren't sent. */
export function defaults(state: State, issue: MockIssue): Record<string, unknown[]> {
  return Object.fromEntries(activeFields(state).flatMap((f) => {
    const c = contextFor(f, issue.projectId, issue.typeId)
    const value = c && startValue(f, c)
    return value ? [[f.id, value]] : []
  }))
}

function invalid(field: string): never {
  throw new ApiError(400, '', { [field]: 'Enter a valid value.' })
}
function name(text: string, key = 'name') {
  if (typeof text !== 'string' || !text.trim() || [...text.trim()].length > 255 || text.includes('\0')) invalid(key)
  return text.trim()
}
function check(options: Option[]) {
  if (options.length > 1000) throw new ApiError(400, 'There can be at most 1000 choices.')
  if (new Set(options.map((o) => o.value.toLowerCase())).size !== options.length ||
      options.some((o) => typeof o.disabled !== 'boolean')) invalid('options')
}
function field(state: State, id?: string, trash = false) {
  if (!state.admins.has(state.me)) throw new ApiError(403, 'Only server administrators can manage custom fields.')
  const f = state.fields.find((x) => x.id === id && (trash || !x.trashed))
  if (!f) throw notFound('The field')
  return f
}
function withOptions(state: State, params: Record<string, string>) {
  const f = field(state, params.fieldId)
  const c = f.contexts.find((x) => x.id === params.contextId)
  if (!c || types[f.kind] !== 'option') throw notFound('The context')
  const others = f.options.filter((o) => o.context !== c.id)
  return { f, c, all: optionsOf(f, c), save: (next: MockOption[]) => { f.options = [...others, ...next] } }
}
const shown = ({ id, value, disabled }: MockOption): Option => ({ id, value, disabled })

function page<T>(query: URLSearchParams, all: T[]) {
  const number = (key: string, fallback: number) => {
    const text = query.get(key)
    if (text === null) return fallback
    if (!/^\d+$/.test(text) || !Number.isSafeInteger(Number(text))) invalid(key)
    return Number(text)
  }
  const startAt = number('startAt', 0)
  const maxResults = Math.min(100, number('maxResults', 50))
  const values = all.slice(startAt, startAt + maxResults)
  return { values, startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length }
}

export function fieldHandlers(system: (view: Views, state: State) => S['Field'][]) {
  const search = (trashed: boolean) => ({ state, view, query }: { state: State; view: Views; query: URLSearchParams }) => {
    if (!state.admins.has(state.me)) throw new ApiError(403)
    const matches = (key: string, value: string) => !query.has(key) || query.getAll(key).flatMap((s) => s.split(',')).includes(value)
    const all = !trashed && matches('type', 'system') ? system(view, state) : []
    if (matches('type', 'custom')) {
      for (const f of state.fields.filter((x) => x.trashed === trashed)) all.push({ id: f.id, key: f.id, description: f.description, contextsCount: f.contexts.length, name: f.name, schema: details(f).schema })
    }
    const order = query.get('orderBy')?.trim() || 'name'
    if (!['name', '+name', '-name'].includes(order)) invalid('orderBy')
    return page(query, all.filter((f) => matches('id', f.id) && f.name.toLowerCase().includes(query.get('query')?.toLowerCase() ?? ''))
      .sort((a, b) => a.name.localeCompare(b.name) * (order === '-name' ? -1 : 1)))
  }
  return {
    createCustomField: ({ state, body }) => {
      if (!state.admins.has(state.me)) throw new ApiError(403)
      if (!body || (body.description != null && typeof body.description !== 'string')) invalid('description')
      if (state.fields.length >= 200) throw new ApiError(400, 'There can be at most 200 fields.')
      const kind = String(body.type).slice(prefix.length)
      if (prefix + kind !== body.type || !Object.hasOwn(types, kind)) invalid('type')
      const title = name(body.name)
      const context = String(state.nextField++)
      const f = { lists: state.fieldLists, id: 'customfield_' + context, name: title, description: body.description ?? '', kind, context, trashed: false, options: [], contexts: [{ id: context, projects: null, types: [], value: '' }] }
      state.fields.push(f)
      state.screens.screens[0]!.fields.push(visibleField(f.id))
      state.screens.version++
      return details(f)
    },
    updateCustomField: ({ state, params, body }) => {
      const f = field(state, params.fieldId)
      if (!object(body) || (body.description != null && typeof body.description !== 'string')) invalid('description')
      if ('type' in body) invalid('type')
      if (body.name !== undefined) f.name = name(body.name)
      f.description = body.description ?? f.description
      return undefined
    },
    trashCustomField: ({ state, params }) => {
      const f = field(state, params.id, true)
      if (f.trashed) invalid('id')
      state.screens.version++
      f.trashed = true
      return {}
    },
    restoreCustomField: ({ state, params }) => {
      const f = field(state, params.id, true)
      if (!f.trashed) invalid('id')
      state.screens.version++
      f.trashed = false
      return {}
    },
    deleteCustomField: ({ state, params, view }) => {
      const f = field(state, params.id, true)
      if (!f.trashed) invalid('id')
      notInMoves(state, f.id)
      state.screens.version++
      for (const s of state.screens.screens) s.fields = s.fields.filter(x => x.key !== f.id)
      for (const s of state.schemes) s.grants = s.grants.filter(g => g.type !== 'userCustomField' || g.value !== f.id)
      for (const s of state.notificationSchemes) s.lines = s.lines.filter(l => l.kind !== 'UserCustomField' || l.value !== f.id)
      state.fields = state.fields.filter((x) => x !== f)
      for (const i of state.issues) delete i.custom?.[f.id]
      const now = Date.now()
      return { id: f.id, self: view.api + '/field/' + f.id, status: 'COMPLETE', elapsedRuntime: 0, finished: now, lastUpdate: now, submitted: now, submittedBy: 0, progress: 100 }
    },
    getFieldUsage: ({ state, params }) => {
      const f = field(state, params.fieldId, true)
      const schemes = state.schemes.filter(s => s.grants.some(g => g.type === 'userCustomField' && g.value === f.id)).length + state.notificationSchemes.filter(s => s.lines.some(l => l.kind === 'UserCustomField' && l.value === f.id)).length
      return { schemes, count: state.issues.filter((i) => i.custom?.[f.id]?.length && seesIssue(state, i)).length }
    },
    getFieldsPaginated: search(false),
    getTrashedFieldsPaginated: search(true),
    ...contextHandlers({ field, page, check: (f, c, text) => !text.trim() || (startValue(f, { ...c, value: text })?.length ?? 0) === (f.kind === 'multiselect' ? text.split(',').length : 1) }),
    getOptionsForContext: ({ state, params, query }) => page(query, withOptions(state, params).all.filter((o) =>
      (!query.has('optionId') || query.get('optionId') === o.id) && o.value.toLowerCase().includes(query.get('query')?.toLowerCase() ?? '')).map(shown)),
    getCustomFieldOption: ({ state, params, view }) => {
      const o = activeFields(state).flatMap((f) => f.options.filter((o) => knowsOption(state, f, o))).find((o) => o.id === params.id)
      if (!o) throw notFound('The choice')
      return { self: view.api + '/customFieldOption/' + o.id, value: o.value }
    },
    createCustomFieldOption: ({ state, params, body }) => {
      const { c, all, save } = withOptions(state, params)
      if (!Array.isArray(body?.options) || !body.options.length) invalid('options')
      const options = body.options.map((o) => {
        if (!o || o.optionId !== undefined) invalid('options')
        return { id: String(state.nextOption++), value: name(o.value, 'options'), disabled: o.disabled ?? false, context: c.id }
      })
      check([...all, ...options])
      save([...all, ...options])
      return { options: options.map(shown) }
    },
    updateCustomFieldOption: ({ state, params, body }) => {
      const { all, save } = withOptions(state, params)
      if (!Array.isArray(body?.options) || !body.options.length) invalid('options')
      const next = structuredClone(all)
      const options = body.options.map((change) => {
        const o = next.find((x) => x.id === change?.id)
        if (!o) invalid('options')
        if (change.value !== undefined) o.value = name(change.value, 'options')
        o.disabled = change.disabled ?? o.disabled
        return o
      })
      if (new Set(options).size !== options.length) invalid('options')
      check(next)
      save(next)
      return { options: options.map(shown) }
    },
    reorderCustomFieldOptions: ({ state, params, body }) => {
      const { all, save } = withOptions(state, params)
      if (!body) invalid('position')
      const { customFieldOptionIds: ids, after, position } = body
      if (!Array.isArray(ids) || !ids.length || (after === undefined) === (position === undefined)) invalid('position')
      const rest = all.filter((o) => !ids.includes(o.id))
      const at = after !== undefined ? rest.findIndex((o) => o.id === after) + 1 : position === 'First' ? 0 : rest.length
      if (rest.length + ids.length !== all.length || (after !== undefined ? !at : !['First', 'Last'].includes(position!))) invalid('position')
      rest.splice(at, 0, ...ids.map((id) => all.find((o) => o.id === id)!))
      save(rest)
      return undefined
    },
    deleteCustomFieldOption: ({ state, params }) => {
      const { f, c, all, save } = withOptions(state, params)
      if (!all.some((o) => o.id === params.optionId)) throw notFound('The choice')
      notInMoves(state, f.id, params.optionId)
      if (state.issues.some((i) => i.custom?.[f.id]?.includes(params.optionId))) throw new ApiError(400, 'This choice is in use. Disable it instead.')
      save(all.filter((o) => o.id !== params.optionId))
      c.value = c.value.split(',').filter((id) => id !== params.optionId).join(',')
      return undefined
    },
  } satisfies Partial<Handlers>
}

const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)
function documentOK(doc: unknown) {
  let length = 0
  function valid(nodes: unknown, depth: number): boolean {
    return depth <= 50 && Array.isArray(nodes) && nodes.every((n) => {
      if (!object(n) || (n.text != null && typeof n.text !== 'string') || typeof n.type !== 'string' || !n.type || (n.type === 'text' && !n.text)) return false
      if (typeof n.text === 'string') length += [...n.text].length
      if (n.marks !== undefined && (!Array.isArray(n.marks) || n.marks.some((m) => !m || (m.type === 'link' &&
        /^(?!https?:|mailto:|tel:)[a-z][a-z0-9+.-]*:/i.test(m.attrs?.href ?? ''))))) return false
      return n.content === undefined || valid(n.content, depth + 1)
    })
  }
  return object(doc) && doc.type === 'doc' && doc.version === 1 && valid(doc.content, 1) && length <= 32767
}

/** Milliseconds in UTC, as the API writes them. Nothing without an offset. */
function moment(text: unknown) {
  const parts = typeof text === 'string' && /^(\d{4}-\d\d-\d\d)(T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d)(\.\d+)?(Z|[+-](?:[01]\d|2[0-3]):?[0-5]\d)$/.exec(text)
  if (!parts) return
  const [, day, time, fraction = '', zone] = parts
  const date = new Date(day! + time! + fraction.slice(0, 4) + zone!.replace(/(\d\d)(\d\d)$/, '$1:$2'))
  const real = new Date(day!)
  if (Number.isNaN(Number(date)) || real.toISOString().slice(0, 10) !== day || date.getUTCFullYear() < 1 || date.getUTCFullYear() > 9999) return
  return date.toISOString().replace('Z', '+0000')
}

export function setCustom(state: State, issue: MockIssue, input: Record<string, unknown>, eligible: (id: string) => boolean) {
  const custom = { ...issue.custom }
  for (const [key, raw] of Object.entries(input)) {
    if (!key.startsWith('customfield_')) continue
    const f = activeFields(state).find((x) => x.id === key)
    const context = f && contextFor(f, issue.projectId, issue.typeId)
    if (!context) invalid(key)
    // Choices of other contexts can stay, like disabled ones.
    const known = [...optionsOf(f, context), ...f.options.filter((o) => o.context !== context.id && custom[key]?.includes(o.id))]
    if (raw === null || (raw === '' && f.kind === 'textfield') || (Array.isArray(raw) && !raw.length)) {
      delete custom[key]
      continue
    }
    if (multiple(f) !== Array.isArray(raw)) invalid(key)
    const values = (Array.isArray(raw) ? raw : [raw]).map((v: unknown) => {
      switch (types[f.kind]) {
        case 'option': {
          if (!object(v)) invalid(key)
          const o = known.find((x) => v.id != null ? x.id === v.id : typeof v.value === 'string' && x.value.toLowerCase() === v.value.toLowerCase())
          if (!o || ((o.disabled || o.context !== context.id) && !custom[key]?.includes(o.id))) invalid(key)
          return o.id
        }
        case 'user': {
          const id = object(v) && (v.accountId ?? v.id)
          if (typeof id !== 'string' || (!eligible(id) && !custom[key]?.includes(id))) invalid(key)
          return id
        }
        case 'number':
          if (typeof v !== 'number' || !Number.isFinite(v) || Number(v.toPrecision(15)) !== v) invalid(key)
          break
        case 'date':
          if (typeof v !== 'string' || !/^\d{4}-\d\d-\d\d$/.test(v) || v.startsWith('0000') || !Number.isFinite(Date.parse(v)) || new Date(v).toISOString().slice(0, 10) !== v) invalid(key)
          break
        case 'datetime':
          return moment(v) ?? invalid(key)
        default:
          if (f.kind === 'textarea' && documentOK(v)) checkPictures(issue, key, v as Doc, custom[key]?.[0] as Doc | undefined)
          if (f.kind === 'textarea' ? !documentOK(v) : typeof v !== 'string' || [...v].length > 255 || v.includes('\0')) invalid(key)
      }
      return v
    })
    if (new Set(values).size !== values.length) invalid(key)
    custom[key] = values
  }
  issue.custom = custom
}

/** The value of a field in the API, as a list of one. Empty without a value. */
function render(f: MockField, list: unknown[], api: string, person: (id: string) => unknown) {
  const all = list.map((v) => {
    if (types[f.kind] === 'option') return choice(api, f.options.find((o) => o.id === v)!)
    if (types[f.kind] === 'user') return person(String(v))
    return v
  })
  return multiple(f) && all.length ? [all] : all
}

export function renderCustom(state: State, issue: MockIssue, api: string, person: (id: string) => unknown) {
  return Object.fromEntries(activeFields(state).map((f) => {
    const [value] = existsFor(f, issue) ? render(f, issue.custom?.[f.id] ?? [], api, person) : []
    return [f.id, value ?? null]
  }))
}

export function customChanges(state: State, before: MockIssue, issue: MockIssue) {
  const items: MockChange['items'] = []
  for (const f of activeFields(state)) {
    const old = before.custom?.[f.id] ?? []
    const next = issue.custom?.[f.id] ?? []
    if (JSON.stringify(old) === JSON.stringify(next)) continue
    const text = (list: unknown[]) => list.map((v) => {
      if (types[f.kind] === 'option') return f.options.find((o) => o.id === v)?.value
      if (types[f.kind] === 'user') return state.users.find((u) => u.accountId === v)?.displayName
      if (f.kind === 'datetime') return `${String(v).slice(0, 19).replace('T', ' ')} UTC`
      return f.kind === 'textarea' ? '' : String(v)
    }).join(', ')
    const ids = (list: unknown[]) => ['option', 'user', 'datetime'].includes(types[f.kind]!) ? list.join(', ') : ''
    items.push({ field: f.id, name: f.name, from: text(old), to: text(next), fromId: ids(old), toId: ids(next) })
  }
  return items
}
