import type { Schemas } from '../api/client'
import { quote } from './query'
import { unescape, type Place } from './scan'

export interface Option {
  /** What is shown, with the matching part in bold. */
  label: { text: string; bold?: boolean }[]
  /** More about it, such as the name of a field that is written as cf[10001]. */
  detail?: string
  /** What goes into the query. */
  insert: string
}
interface Field {
  text: string
  name: string
  id: string
  detail?: string
  operators: string[]
  types: string[]
  values: boolean
  sorts: boolean
}
export interface Reference {
  fields: Field[]
  functions: { text: string; list: boolean; types: string[] }[]
  reserved: Set<string>
}

const unquote = (text: string) => (text.startsWith('"') ? unescape(text.slice(1, -1)) : text)

export function readReference(data: Schemas['JQLReferenceData']): Reference {
  return {
    fields: (data.visibleFieldNames ?? []).map((f) => {
      const text = f.value ?? '', name = unquote(text), id = f.cfid ?? ''
      const title = f.displayName?.replace(` - ${id}`, '')
      return {
        text, name, id, ...(name === id && { detail: title }),
        operators: f.operators ?? [], types: f.types ?? [], values: f.auto === 'true', sorts: f.orderable === 'true',
      }
    }),
    functions: (data.visibleFunctionNames ?? []).map((f) => ({ text: f.value ?? '', list: f.isList === 'true', types: f.types ?? [] })),
    reserved: new Set(data.jqlReservedWords),
  }
}

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
export const fieldOf = ({ fields }: Reference, name: string) => fields.find((f) => same(f.name, name) || (!!f.id && same(f.id, name)))

const plain = (text: string): Option['label'] => [{ text }]
/** The functions that need an argument, and what it is. */
const withArgument: Record<string, Place['kind']> = {
  'membersOf()': 'group', 'linkedIssues()': 'linked', 'latestReleasedVersion()': 'project', 'earliestUnreleasedVersion()': 'project',
}
/** The caret is at such an argument, which ends with ). */
const isArgument = (place: Place) => Object.values(withArgument).includes(place.kind)

/** Whether the server knows values for this place. */
export function asks(place: Place, reference: Reference) {
  if ([...place.typed].length > 255) return false
  const field = fieldOf(reference, place.field)
  if (isArgument(place)) return reference.functions.some((f) => withArgument[f.text] === place.kind && fits(f, field))
  return place.kind === 'value' && !!field?.values && !place.operator.startsWith('is') && field.operators.includes(place.operator)
}

/** The fields, operators, functions and words of JQL that fit in this place. */
export function suggest(place: Place, reference: Reference): Option[] {
  const typed = place.typed.toLowerCase()
  const words = (...all: string[]) => (place.quoted ? [] : all.filter((w) => w.toLowerCase().startsWith(typed)))
    .map((w): Option => ({ label: plain(w), insert: `${w} ` }))
  const field = fieldOf(reference, place.field)
  switch (place.kind) {
    case 'field':
    case 'sort': {
      const found = reference.fields.filter((f) => (place.kind === 'field' || f.sorts) && [f.name, f.detail ?? ''].some((x) => x.toLowerCase().includes(typed)))
      const later = (f: Field) => Number(!f.name.toLowerCase().startsWith(typed))
      return [
        ...found.sort((a, b) => later(a) - later(b)).map((f) => ({ label: plain(f.name), detail: f.detail, insert: `${f.text} ` })),
        ...(place.kind === 'field' ? words('NOT', ...(place.first ? ['ORDER BY'] : [])) : []),
      ]
    }
    case 'operator': {
      // Without a function for the whole list, only ( can follow IN.
      const lists = reference.functions.some((f) => f.list && fits(f, field))
      return words(...(field?.operators ?? []).map((o) => o.toUpperCase()))
        .map((o) => (/IN $/.test(o.insert) && !lists ? { ...o, insert: `${o.insert}(` } : o))
    }
    case 'value': {
      if (!field?.operators.includes(place.operator) || place.quoted) return []
      if (place.operator === 'is') return words('EMPTY', 'NOT EMPTY')
      if (place.operator === 'is not') return words('EMPTY')
      const functions = reference.functions.filter((f) => fits(f, field) && f.text.toLowerCase().includes(typed) &&
        (place.list === 'before' || (place.list ? !f.list || !(f.text in withArgument) : !f.list && ['=', '!='].includes(place.operator))))
      return [
        ...functions.map((f): Option => ({
          label: plain(f.text),
          // A list with an argument is never inside another one.
          insert: f.text in withArgument ? (place.list === 'before' && !f.list ? '(' : '') + f.text.slice(0, -1)
            : f.list && place.list === 'before' ? `${f.text} ` : inList(f.text, place),
        })),
        ...(['=', '!='].includes(place.operator) && field.operators.includes('is') ? words('EMPTY') : []),
      ]
    }
    case 'join': return words('AND', 'OR', ...(place.top ? ['ORDER BY'] : []))
    case 'direction': return words('ASC', 'DESC').map((o) => ({ ...o, insert: o.insert.trim() }))
    case 'group':
    case 'linked':
    case 'project': return []
  }
}
const fits = (f: Reference['functions'][number], field?: Field) => f.types.some((type) => field?.types.includes(type))
const inList = (text: string, place: Place) => (place.list ? (place.list === 'before' ? '(' : '') + text : `${text} `)

/** A value from the server, in quotes unless it can go without. */
export function valueOption(place: Place, reference: Reference, value: string, displayName = value): Option {
  const bare = /^[\p{L}\p{N}_][\p{L}\p{N}_.@+-]*$/u.test(value) && !reference.reserved.has(value.toLowerCase())
  const text = place.quoted || place.kind === 'group' || !bare ? quote(value) : value
  return { label: readHTML(displayName), insert: isArgument(place) ? `${text}) ` : inList(text, place) }
}

/** What the server says about a value, without the marks of the matching part. */
export const plainText = (html: string) => readHTML(html).map((l) => l.text).join('')

/** The server marks the matching part with <b>. This reads the text and never adds HTML to the page. */
function readHTML(html: string): Option['label'] {
  const nodes = new DOMParser().parseFromString(html, 'text/html').body.childNodes
  return Array.from(nodes, (n) => ({ text: n.textContent ?? '', bold: n.nodeName === 'B' }))
}

/** Puts a suggestion in its place and says where the caret goes. */
export function insert(query: string, place: Place, option: Option) {
  const before = query.slice(0, place.from)
  let after = query.slice(place.to)
  let text = (/[^\s(]$/.test(before) ? ' ' : '') + option.insert
  if (isArgument(place) && after.trimStart().startsWith(')')) text = text.slice(0, -2)
  else if (/^[),]/.test(after)) text = text.trimEnd()
  else if (text.endsWith(' ')) after = after.trimStart()
  return { query: before + text + after, caret: before.length + text.length }
}
