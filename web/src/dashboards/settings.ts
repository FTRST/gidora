import { isFixed, most } from '../search/columns'

/** The property of a gadget that holds its settings. */
export const property = 'config'

/** The gadgets that can be added. `title` is what the server calls one without a
 * title of its own, which is shown in the reader's language. */
export const modules = [
  { key: 'gidora:filter-results', title: 'Filter results', name: 'dashboard.filterResults' },
  { key: 'gidora:my-issues', title: 'My open issues', name: 'dashboard.myIssues' },
  { key: 'gidora:field-counts', title: 'Issues by field', name: 'dashboard.fieldCounts' },
  { key: 'gidora:text', title: 'Text', name: 'editor.text' },
]
/** Not shown yet, but the API can add them. */
const reports = [
  { key: 'gidora:created-finished', title: 'Created and finished', name: 'progress.createdAndFinished' },
  { key: 'gidora:sprint-burndown', title: 'Sprint burndown', name: 'dashboard.burndown' },
  { key: 'gidora:velocity', title: 'Velocity', name: 'progress.velocity' },
]
export const canShow = (key?: string) => modules.some((m) => m.key === key)
/** The message for a title that nobody chose. */
export const usualTitle = (key?: string, title?: string) => [...modules, ...reports].find((m) => m.key === key && m.title === title)?.name

export interface Config {
  filterId: string
  columns: string[]
  rows: number
  field: string
  values: number
  text: string
}
export const sizes = [5, 10, 20, 50]

const count = (value: unknown) => typeof value === 'number' && value >= 1 ? Math.min(50, Math.floor(value)) : 10
const id = (value: unknown) => /^[1-9]\d{0,17}$/.test(String(value)) ? String(value) : ''

/** Reads settings that can be any JSON, because the API takes them as they come. */
export function readConfig(value: unknown): Config {
  const from = (typeof value === 'object' && value ? value : {}) as Partial<Record<keyof Config, unknown>>
  const columns = Array.isArray(from.columns) ? from.columns.filter((c): c is string => typeof c === 'string' && !isFixed(c)) : ['status', 'priority']
  return {
    filterId: id(from.filterId),
    columns: [...new Set(columns)].slice(0, most),
    rows: count(from.rows),
    field: typeof from.field === 'string' && from.field ? from.field : 'status',
    values: count(from.values),
    text: typeof from.text === 'string' ? from.text : '',
  }
}

/** Only what this gadget uses. */
export function writeConfig(module: string, { filterId, columns, rows, field, values, text }: Config) {
  switch (module) {
    case 'gidora:filter-results': return { filterId, columns, rows }
    case 'gidora:my-issues': return { columns, rows }
    case 'gidora:field-counts': return { ...(filterId && { filterId }), field, values }
    default: return { text }
  }
}

/** The server takes settings of up to 32768 bytes. */
export const tooLong = (config: object) => new TextEncoder().encode(JSON.stringify(config)).length > 32768
