import { doc, seesIssue, visiblePriorities, prioritiesOf, type Action, type Doc, type MockIssue, type State } from './data.ts'
import { ApiError } from './errors.ts'
import { setCustom, type MockField } from './fields.ts'
import { can } from './permissions.ts'

// What a move does besides changing the status, as internal/issues/actions.go in the server.
const assigning = 'system:change-assignee'
const updating = 'system:update-field'
const maxActions = 20
const types = ['to-selected-user', 'to-current-user', 'to-unassigned', 'to-default-user']
const core = ['summary', 'description', 'labels', 'priority', 'duedate']
const takesMore = ['summary', 'description', 'labels', 'textfield', 'textarea', 'multiselect', 'multiuserpicker']
const isObject = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v)

const list = (text: string) => text.split(',').map((id) => id.trim())
const words = (text: string) => text.split(/\s+/).filter(Boolean)
function plain(text: string): Doc {
  const paragraphs = text.split(/\r?\n[^\S\n]*\r?\n/).filter((p) => p.trim())
  return { ...doc(), content: paragraphs.map((p) => ({
    type: 'paragraph',
    content: p.split(/\r?\n/).filter((line) => line.trim()).flatMap((text, n) => [...(n ? [{ type: 'hardBreak' }] : []), { type: 'text', text }]),
  })) }
}

/** The text of an action as the API takes it for a custom field of this kind. */
export function custom(kind: string, text: string): unknown {
  if (!text.trim()) return null
  switch (kind) {
    case 'textfield': return text
    case 'textarea': return plain(text)
    case 'float': return /^-?(0|[1-9]\d*)(\.\d+)?(e[+-]?\d+)?$/i.test(text.trim()) ? Number(text) : text
    case 'select': return { id: text.trim() }
    case 'userpicker': return { accountId: text.trim() }
    case 'multiselect': return list(text).map((id) => ({ id }))
    case 'multiuserpicker': return list(text).map((accountId) => ({ accountId }))
  }
  return text.trim()
}

/** Changes the issue, or says what is wrong and leaves it as it is. */
function update(s: State, issue: MockIssue, field: string, mode: string, text: string, priorities = visiblePriorities(s)): string {
  const more = mode === 'append'
  switch (field) {
    case 'summary': {
      const summary = (more ? `${issue.summary} ${text.trim()}` : text).trim()
      if (!summary || /[\r\n]/.test(summary) || [...summary].length > 255) return 'Enter one line of up to 255 characters.'
      issue.summary = summary
      break
    }
    case 'description': {
      const next = text.trim() ? plain(text) : null
      issue.description = more && next ? { ...(issue.description ?? next), content: [...(issue.description?.content ?? []), ...next.content] } : next
      break
    }
    case 'labels':
      if (words(text).some((l) => [...l].length > 255)) return 'A label can have at most 255 characters.'
      issue.labels = [...new Set([...(more ? issue.labels : []), ...words(text)])]
      break
    case 'priority':
      if (!priorities.some((p) => p.id === text.trim())) return 'Choose a priority.'
      issue.priorityId = text.trim()
      break
    case 'duedate': {
      const day = text.trim()
      if (day && (!/^\d{4}-\d\d-\d\d$/.test(day) || !Number.isFinite(Date.parse(day)) || new Date(day).toISOString().slice(0, 10) !== day)) return 'Use a date such as 2027-01-31.'
      issue.duedate = day || null
    }
  }
  return ''
}

/** Reads and checks the actions of a move for a workflow that is being saved. */
export function parseActions(s: State, move: string, sent: unknown, priorities = visiblePriorities(s)): Action[] | undefined {
  if (sent == null || sent === '' || (typeof sent === 'object' && !Object.keys(sent).length)) return
  const bad = (text: string) => new ApiError(400, `Actions of the move "${move}": ${text}`)
  if (!Array.isArray(sent)) throw bad('send a list.')
  if (sent.length > maxActions) throw bad(`use at most ${maxActions}.`)
  const person = (id: string) => s.users.some((u) => u.accountId === id)
  // What is in the trash, disabled or only in some projects can stay.
  const everything: State = { ...s, fields: s.fields.map((f) => ({ ...f, trashed: false, contexts: [{ id: f.context, projects: null, types: [], value: '' }],
    options: f.options.map((o) => ({ ...o, disabled: false, context: f.context })) })) }
  return sent.map((item: unknown): Action => {
    if (!isObject(item) || Object.keys(item).some((k) => !['id', 'ruleKey', 'parameters'].includes(k))) throw bad('each needs a ruleKey and parameters.')
    if (item.id != null && typeof item.id !== 'string') throw bad('an ID is text.')
    const p = (item.parameters ?? {}) as Record<string, string>
    if (!isObject(p) || Object.values(p).some((v) => typeof v !== 'string' || v.includes('\0'))) throw bad('send the parameters as text, by name.')
    const allowed = item.ruleKey === assigning ? ['type', ...(p.type === 'to-selected-user' ? ['accountId'] : [])] : ['field', 'mode', 'value']
    const parameters = Object.fromEntries(Object.entries(p).filter(([name, v]) => v || allowed.includes(name)))
    const extra = Object.keys(parameters).find((name) => !allowed.includes(name))
    if (extra) throw bad(`unsupported parameter ${extra}.`)
    if (item.ruleKey === assigning) {
      if (!types.includes(p.type ?? '')) throw bad('the type isn’t supported.')
      if (p.type === 'to-selected-user' && !person(p.accountId ?? '')) throw bad(`the person "${p.accountId}" doesn’t exist.`)
    } else if (item.ruleKey === updating) {
      const { field = '', mode = '', value = '' } = p
      const f = s.fields.find((x) => x.id === field)
      const kind = f?.kind ?? field
      if (!f && !core.includes(field)) throw bad(`${field}: This field doesn’t exist or can’t be set.`)
      if (!['append', 'replace'].includes(mode)) throw bad('choose the mode replace or append.')
      if (mode === 'append' && (!takesMore.includes(kind) || !value.trim())) throw bad(`${field}: Nothing can be added.`)
      const blank = { summary: '', labels: [], description: null } as unknown as MockIssue
      if (f) {
        try {
          setCustom(everything, blank, { [field]: custom(kind, value) }, person)
        } catch {
          throw bad(`${field}: Enter a valid value for this field.`)
        }
        if (/^(multi)?(select|userpicker)$/.test(kind)) parameters.value = list(value).join(',')
      } else {
        const wrong = update(s, blank, field, mode, value, priorities)
        if (wrong) throw bad(`${field}: ${wrong}`)
      }
    } else throw bad('this rule isn’t supported.')
    return { id: (item.id as string | undefined) || null, ruleKey: item.ruleKey as string, parameters }
  })
}

/** Does what still fits. An action that has become stale never stops a move. */
export function act(s: State, issue: MockIssue, actions: Action[] = [], creating = false) {
  const eligible = (id: string) => s.users.some((u) => u.accountId === id && u.active) && can(s, 'ASSIGNABLE_USER', issue.projectId, id)
  for (const { ruleKey, parameters: p } of actions) {
    if (ruleKey === assigning) {
      const id = p.type === 'to-current-user' ? s.me : p.type === 'to-selected-user' ? p.accountId! : null
      const next = { ...issue, assignee: id }
      if (id && (!eligible(id) || !seesIssue(s, next, id))) continue
      if (creating && !seesIssue(s, next)) continue
      issue.assignee = id
    } else if (core.includes(p.field!)) update(s, issue, p.field!, p.mode!, p.value ?? '', prioritiesOf(s, issue.projectId))
    else {
      const f = s.fields.find((x) => x.id === p.field && !x.trashed)
      if (f) updateCustom(s, issue, f, p.mode === 'append', p.value ?? '', eligible)
    }
  }
}

function updateCustom(s: State, issue: MockIssue, f: MockField, more: boolean, text: string, eligible: (id: string) => boolean) {
  const now = more ? (issue.custom?.[f.id] ?? []) : []
  const attempt = (value: unknown) => {
    const next = { ...issue, custom: { ...issue.custom } }
    try {
      setCustom(s, next, { [f.id]: value }, eligible)
      return next.custom[f.id] ?? []
    } catch {
      return
    }
  }
  let value = custom(f.kind, text)
  let found: unknown[] | undefined
  if (Array.isArray(value)) {
    found = value.flatMap((one) => attempt([one]) ?? [])
    if (!found.length) return
    found = [...new Set([...now, ...found])]
  } else {
    if (now.length && f.kind === 'textfield') value = `${now[0]} ${text.trim()}`
    if (now.length && f.kind === 'textarea') value = { ...(now[0] as Doc), content: [...(now[0] as Doc).content, ...(value as Doc).content] }
    found = attempt(value)
  }
  if (!found) return
  issue.custom = { ...issue.custom, [f.id]: found }
  if (!found.length) delete issue.custom[f.id]
}

/** The workflows with an action that names a field, or one of its choices. */
export function notInMoves(s: State, field: string, option?: string) {
  const flows = s.workflows.filter((f) => f.transitions.some((t) => t.actions?.some(({ parameters: p }) =>
    p.field === field && (!option || list(p.value ?? '').includes(option))))).map((f) => f.name).sort()
  if (flows.length) throw new ApiError(409, `First remove the ${option ? 'choice' : 'field'} from the moves of these workflows: ${flows.join(', ')}.`)
}
