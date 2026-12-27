import type { Schemas } from '../api/client'
import { readTime } from '../app/dates'
import { textLength, type Doc } from '../richtext/doc'
import type { Option } from './choices'

export interface Custom {
  key: string
  name: string
  kind: string
  options: Option[]
  /** The default value for a new issue. */
  start?: unknown
}
/** The fields with components or versions of the project. */
export const partLabels = { components: 'issue.components', versions: 'issue.versions', fixVersions: 'issue.fixVersions' }
export type PartField = keyof typeof partLabels
export const partFields = Object.keys(partLabels) as PartField[]
export const isPartField = (key: string): key is PartField => Object.hasOwn(partLabels, key)
/** The components or versions of a project, for the control of a field with several choices. */
export const partField = (key: PartField, options: Option[]): Custom => ({ key, name: '', kind: 'multiselect', options })
export const partOptions = (list?: readonly { id?: string; name?: string }[]): Option[] => list?.map((c) => ({ value: c.id!, label: c.name! })) ?? []
export type Draft = string | Doc | null | Option[]

export function customFields(fields: Schemas['FieldMetadata'][]): Custom[] {
  return fields.filter(f => f.key.startsWith('customfield_')).map(f => ({
    key: f.key, name: f.name, kind: f.schema.custom!.split(':').pop()!,
    options: (f.allowedValues as { id: string; value: string }[] | undefined)?.map(o => ({ value: o.id, label: o.value })) ?? [],
    start: f.defaultValue,
  }))
}

// The browser's time zone decides what these mean. Seconds are left out.
const pad = (n: number, length = 2) => String(n).padStart(length, '0')
const clock = (d: Date) => `${pad(d.getFullYear(), 4)}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`

/** The moment of a date and time here. Nothing if there is none, such as in the
 * hour that a clock change skips. When an hour repeats, it's the first one, or
 * the one with the same offset as the value before. */
function moment(text: string, before?: unknown) {
  if (typeof before === 'string') {
    const same = new Date(Date.parse(text + 'Z') + readTime(before).getTimezoneOffset() * 60000)
    if (clock(same) === text) return same
  }
  const date = new Date(text)
  return clock(date) === text ? date : undefined
}

/** The time zone for the hint, with its offset at the time in the draft. */
export function timeZone(draft: Draft, before?: unknown) {
  const date = (typeof draft === 'string' && moment(draft, before)) || new Date()
  const format = new Intl.DateTimeFormat('en', { timeZoneName: 'longOffset' })
  const offset = format.formatToParts(date).find((p) => p.type === 'timeZoneName')!.value
  const name = format.resolvedOptions().timeZone
  // Both read from left to right, also in Hebrew.
  return `\u2066${name} (${offset.replace('GMT', 'UTC')})\u2069`
}

export const peopleField = (f: Custom) => f.kind === 'userpicker' || f.kind === 'multiuserpicker'

export function draftFor(f: Custom, value: unknown): Draft {
  if (f.kind === 'textarea') return (value ?? null) as Doc | null
  if (peopleField(f) || f.kind.endsWith('select')) {
    const values = value == null ? [] : Array.isArray(value) ? value : [value]
    return values.map(v => peopleField(f) ? { value: v.accountId, label: v.displayName } : { value: v.id, label: v.value })
  }
  if (f.kind === 'datetime' && value != null) return clock(readTime(String(value)))
  return String(value ?? '')
}

// Count digits before conversion. A browser number would round the sixteenth.
function decimal(input: string, locale: string) {
  const separator = new Intl.NumberFormat(locale).format(1.1)[1]!
  const text = input.trim().replace(separator, '.')
  const match = /^([+-]?)(\d*)(?:\.(\d*))?([eE][+-]?\d+)?$/.exec(text)
  if (!match || (!match[2] && !match[3])) return
  const digits = (match[2]! + (match[3] ?? '')).replace(/^0+|0+$/g, '')
  if (!digits) return 0
  const n = Number(text)
  if (digits.length > 15 || !Number.isFinite(n) || !n) return
  if (Math.abs(n) >= 1e-307) return n
  // Subnormal numbers can lose digits even with just two significant figures.
  const raw = (JSON as JSON & { rawJSON?: (s: string) => unknown }).rawJSON
  const integer = match[2]!.replace(/^0+/, '') || '0'
  return raw?.((n < 0 ? '-' : '') + integer + (match[3] ? '.' + match[3] : '') + (match[4] ?? ''))
}

/** `before` is the value that the draft started from. */
export function encode(f: Custom, draft: Draft, locale: string, before?: unknown): { value?: unknown; error?: string } {
  if (draft === '' || draft === null) return { value: null }
  if (Array.isArray(draft)) {
    const values = draft.map(o => peopleField(f) ? { accountId: o.value } : { id: o.value })
    return { value: !values.length ? null : f.kind.startsWith('multi') ? values : values[0] }
  }
  if (typeof draft !== 'string') return textLength(draft) > 32767 ? { error: 'custom.longText' } : { value: draft }
  if (f.kind === 'float') {
    const value = decimal(draft, locale)
    return value === undefined ? { error: 'custom.number' } : { value }
  }
  if (f.kind === 'datetime') {
    // Only a complete date and time can be read at all.
    if (Number.isNaN(Date.parse(draft + 'Z'))) return { error: 'custom.dateTime' }
    const value = moment(draft, before)
    return value ? { value: value.toISOString() } : { error: 'custom.skippedTime' }
  }
  if (f.kind === 'textfield' && [...draft].length > 255) return { error: 'custom.shortText' }
  return { value: draft }
}
