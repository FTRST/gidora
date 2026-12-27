import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import { useDates } from '../app/dates'
import type { Choice } from '../fields/fields'
import type { Option } from '../issues/choices'
import { draftFor, encode, type Custom, type Draft as Value } from '../issues/customFields'
import { useNames } from '../issues/names'
import { isolate } from '../permissions/schemes'
import type { Named } from './rules'

/** Something that a move does besides changing the status. */
export type Action = { id?: string | null; ruleKey: string; parameters: Record<string, string> }
export type NamedField = { key: string; name: string; kind: string; trashed: boolean; options?: Choice[] }
/** The names of what actions can stand for. Choices are there once someone needs them. */
export type ActionNames = {
  fields: NamedField[]
  priorities: { id: string; name: string }[]
  people: Named['people']
  /** Only for automation rules, which belong to one project: its statuses, who can be
   * assigned issues there, and which of the built-in fields can be set. */
  rule?: { statuses: { id: string; name: string }[]; assignable: Option[]; targets?: Option[]; core: string[] }
}

export const maxActions = 20 // as the server
export const maxRuleActions = 10
const maxRuleText = 10_000
const moving = 'gidora:move'
const commenting = 'gidora:comment'
const assigning = 'system:change-assignee'
const updating = 'system:update-field'
export const core: Record<string, string> = {
  summary: 'issue.summary', description: 'issue.description', labels: 'issue.labels', priority: 'issue.priority', duedate: 'issue.dueDate',
}
const takesMore = ['summary', 'description', 'labels', 'textfield', 'textarea', 'multiselect', 'multiuserpicker']
const always = ['summary', 'priority'] // never empty

export type What = 'person' | 'mover' | 'nobody' | 'replace' | 'append' | 'clear' | 'move' | 'comment' | 'notify' | 'request'
export const needsField = (what: What | '') => what === 'replace' || what === 'append' || what === 'clear'
export const fits = (what: What | '', kind: string) =>
  what === 'append' ? takesMore.includes(kind) : what !== 'clear' || !always.includes(kind)
export const holdsPeople = (kind: string) => kind === 'userpicker' || kind === 'multiuserpicker'
const long = (kind: string) => kind === 'description' || kind === 'textarea'

/** What the editor changes. People and choices are lists, everything else is text. */
export type Draft = { what: What | ''; field: string; value: Value }

export function readActions(list?: (Schemas['WorkflowRuleConfiguration'] | null)[]): Action[] | undefined {
  if (!list?.length) return
  return list.map((a) => ({ ...(a!.id && { id: a!.id }), ruleKey: a!.ruleKey, parameters: a!.parameters ?? {} }))
}

/** The people and fields that actions name. */
export const actionPeople = (list: Action[] = [], kindOf: (field: string) => string) => list.flatMap(({ parameters: p }) =>
  p.accountId ? [p.accountId] : holdsPeople(kindOf(p.field ?? '')) ? ids(p.value) : [])
const ids = (text = '') => text.split(',').filter(Boolean)

export const kindIn = (names: Pick<ActionNames, 'fields'>, field = '') => names.fields.find((f) => f.key === field)?.kind ?? field
export const asCustom = (f: NamedField, disabled = ''): Custom => ({
  key: f.key, name: f.name, kind: f.kind,
  options: f.options?.map((o) => ({ value: o.id, label: isolate(o.value) + (o.disabled ? disabled : '') })) ?? [],
})
export const emptyValue = (kind: string): Value => holdsPeople(kind) || kind.endsWith('select') ? [] : ''

export function whatOf({ ruleKey, parameters: p }: Action): What {
  if (ruleKey === 'gidora:notify') return 'notify'
  if (ruleKey === 'gidora:request') return 'request'
  if (ruleKey === moving) return 'move'
  if (ruleKey === commenting) return 'comment'
  if (ruleKey === updating) return p.mode === 'append' ? 'append' : p.value?.trim() ? 'replace' : 'clear'
  return p.type === 'to-selected-user' ? 'person' : p.type === 'to-current-user' ? 'mover' : 'nobody'
}

/** `label` names a choice or a person. */
export function toDraft(action: Action, names: ActionNames, label: (field: string, id: string) => string): Draft {
  const what = whatOf(action)
  const { field = '', value = '', accountId } = action.parameters
  const options = (list: string[]): Option[] => list.map((id) => ({ value: id, label: label(field, id) }))
  if (what === 'person') return { what, field: '', value: options([accountId!]) }
  if (what === 'move') return { what, field: '', value: action.parameters.statusId ?? '' }
  if (what === 'comment') return { what, field: '', value: action.parameters.text ?? '' }
  const custom = names.fields.find((f) => f.key === field)
  if (what === 'clear' || !custom) return { what, field, value: what === 'clear' ? emptyValue(kindIn(names, field)) : value }
  if (Array.isArray(emptyValue(custom.kind))) return { what, field, value: options(ids(value)) }
  return { what, field, value: long(custom.kind) ? value : draftFor(asCustom(custom), value) }
}

/** The action, or the message for the control that is wrong. */
export function toAction(draft: Draft, names: ActionNames, locale: string, before?: string): { action?: Action; error?: string } {
  const made = read(draft, names, locale, before)
  const long = names.rule && made.action && Object.values(made.action.parameters).some((text) => [...text].length > maxRuleText)
  return long ? { error: 'automation.textTooLong' } : made
}
function read({ what, field, value }: Draft, names: ActionNames, locale: string, before?: string): { action?: Action; error?: string } {
  const assign = (type: string, accountId?: string) => ({ action: { ruleKey: assigning, parameters: { type, ...(accountId && { accountId }) } } })
  if (what === 'mover') return assign('to-current-user')
  if (what === 'nobody') return assign('to-unassigned')
  const empty = Array.isArray(value) ? !value.length : typeof value !== 'string' || !value.trim()
  if (what === 'person') return empty ? { error: 'groups.choose' } : assign('to-selected-user', (value as Option[])[0]!.value)
  if (what === 'move') return empty ? { error: 'automation.chooseStatus' } : { action: { ruleKey: moving, parameters: { statusId: value as string } } }
  if (what === 'comment') return empty ? { error: 'comment.missing' } : { action: { ruleKey: commenting, parameters: { text: value as string } } }
  const update = (text: string) => ({ action: { ruleKey: updating, parameters: { field, mode: what === 'append' ? 'append' : 'replace', value: text } } })
  if (what === 'clear') return update('')
  const kind = kindIn(names, field)
  if (empty) return { error: kind === 'summary' ? 'issue.summaryMissing' : holdsPeople(kind) ? 'groups.choose' : 'actions.valueMissing' }
  if (Array.isArray(value)) return update(value.map((o) => o.value).join(','))
  const text = value as string
  if (long(kind)) return [...text].length > 32767 ? { error: 'custom.longText' } : update(text)
  if (kind === 'summary') return [...text.trim()].length > 255 ? { error: 'issue.summaryTooLong' } : update(text)
  if (kind === 'labels') return text.split(/\s+/).some((l) => [...l].length > 255) ? { error: 'issue.labelTooLong' } : update(text.trim())
  const custom = names.fields.find((f) => f.key === field)
  if (!custom) return update(text)
  const sent = encode(asCustom(custom), text, locale, before)
  if (sent.error) return { error: sent.error }
  return update(custom.kind === 'float' ? JSON.stringify(sent.value) : String(sent.value))
}

/** Says actions in words, and what no longer works. */
export function useActionText(names: () => ActionNames) {
  const { t, locale } = useI18n()
  const translate = useNames()
  const { formatDate, formatTime } = useDates()

  /** Something without a name. People who manage a workflow can look up an ID, others can't. */
  const unknown = (id: string) => names().rule ? t('automation.unavailable') : isolate(id)

  function field(key = '') {
    if (Object.hasOwn(core, key)) return t(core[key]!)
    const found = names().fields.find((f) => f.key === key)
    const name = isolate(found?.name ?? key)
    return found?.trashed ? t('actions.inTrash', { name }) : name
  }
  function person(id: string) {
    const found = names().people[id]
    if (!found?.name) return unknown(id)
    const name = isolate(found.name)
    return found.active === false ? t('actions.inactive', { name }) : name
  }
  function option(key: string, id: string) {
    const found = names().fields.find((f) => f.key === key)?.options?.find((o) => o.id === id)
    if (!found) return unknown(id)
    const name = isolate(found.value)
    return found.disabled ? t('actions.disabled', { name }) : name
  }
  const named = (key: string, id: string) => !key || holdsPeople(kindIn(names(), key)) ? person(id) : option(key, id)
  const priority = (id: string) => translate('priority', names().priorities.find((p) => p.id === id)?.name ?? id)

  function status(id: string) {
    const found = names().rule?.statuses.find((s) => s.id === id)
    return found ? isolate(translate('status', found.name)) : unknown(id)
  }
  function short(text: string) {
    const all = [...text.trim()]
    return isolate(all.length > 100 ? all.slice(0, 100).join('') + '…' : all.join(''))
  }

  function value(key: string, text: string) {
    const kind = kindIn(names(), key)
    if (Array.isArray(emptyValue(kind))) return ids(text).map((id) => named(key, id)).join(' · ')
    if (kind === 'priority') return priority(text)
    if (kind === 'duedate' || kind === 'datepicker') return formatDate(text)
    if (kind === 'datetime') return formatTime(text)
    if (kind === 'float') return new Intl.NumberFormat(locale.value, { maximumSignificantDigits: 15 }).format(text as unknown as number)
    return short(text)
  }
  function action(a: Action) {
    const { field: key = '', value: text = '', accountId = '' } = a.parameters
    const what = whatOf(a)
    if (names().rule && needsField(what) && !Object.hasOwn(core, key) && !names().fields.some((f) => f.key === key)) return t('automation.fieldGone')
    switch (what) {
      case 'notify': {
        const recipients = ids(a.parameters.recipients).map((id) => isolate(names().rule?.targets?.find((o) => o.value === id)?.label ?? unknown(id)))
        return t('automation.tell', { recipients: recipients.join(' · '), text: short(a.parameters.text ?? '') })
      }
      case 'request': {
        const { host, url } = a.parameters
        return t('automation.sendTo', { host: isolate(host ?? (url && URL.canParse(url) ? new URL(url).host : t('automation.unavailable'))) })
      }
      case 'move': return t('automation.toStatus', { status: status(a.parameters.statusId ?? '') })
      case 'comment': return t('automation.withComment', { text: short(a.parameters.text ?? '') })
      case 'person': return t('actions.toPerson', { person: person(accountId) })
      case 'mover': return t('actions.mover')
      case 'nobody': return t('actions.nobody')
      case 'clear': return t('actions.cleared', { field: field(key) })
    }
    return t(what === 'append' ? 'actions.appended' : 'actions.replaced', { field: field(key), value: value(key, text) })
  }
  return { action, field, named, priority, value }
}
