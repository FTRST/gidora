import type { Schemas } from '../api/client'
import { textLength, type Doc } from '../richtext/doc'
import type { Option } from './choices'

export interface Custom {
  key: string
  name: string
  kind: string
  options: Option[]
}
export type Draft = string | Doc | null | Option[]

export function customFields(fields: Schemas['FieldMetadata'][]): Custom[] {
  return fields.filter(f => f.key.startsWith('customfield_')).map(f => ({
    key: f.key, name: f.name, kind: f.schema.custom!.split(':').pop()!,
    options: (f.allowedValues as { id: string; value: string }[] | undefined)?.map(o => ({ value: o.id, label: o.value })) ?? [],
  }))
}

export const peopleField = (f: Custom) => f.kind === 'userpicker' || f.kind === 'multiuserpicker'

export function draftFor(f: Custom, value: unknown): Draft {
  if (f.kind === 'textarea') return (value ?? null) as Doc | null
  if (peopleField(f) || f.kind.endsWith('select')) {
    const values = value == null ? [] : Array.isArray(value) ? value : [value]
    return values.map(v => peopleField(f) ? { value: v.accountId, label: v.displayName } : { value: v.id, label: v.value })
  }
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

export function encode(f: Custom, draft: Draft, locale: string): { value?: unknown; error?: string } {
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
  if (f.kind === 'textfield' && [...draft].length > 255) return { error: 'custom.shortText' }
  return { value: draft }
}
