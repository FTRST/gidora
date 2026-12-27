import type { components } from '../src/api/schema'
import { componentsOf } from './components.ts'
import { versionFields, versionsOf } from './versions.ts'
import { contextFor } from './contexts.ts'
import { categoryOf, type Doc, type MockIssue, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { can } from './permissions.ts'

type S = components['schemas']
const builtins = ['description', 'assignee', 'priority', 'labels', 'components', 'versions', 'fixVersions', 'duedate', 'reporter', 'timetracking']
/** Only moves use these. */
const forMoves = ['comment', 'resolution']
export const visibleField = (key: string) => ({ key, create: true, edit: true, page: true, required: false })
export function initialScreens(): S['ScreenCatalogue'] {
  return { version: 1, assignments: [], screens: [{ id: '1', name: 'Default', fields: builtins.map(visibleField) }] }
}

function active(state: State, key: string) {
  return builtins.includes(key) || forMoves.includes(key) || state.fields.some(f => f.id === key && !f.trashed)
}

export function catalogue(state: State) {
  return {
    version: state.screens.version,
    screens: state.screens.screens.map(s => ({ ...s, fields: s.fields.filter(f => active(state, f.key)) })),
    assignments: state.screens.assignments.filter(a => state.projects.some(p => p.id === a.projectId && can(state, 'BROWSE_PROJECTS', p.id))),
  }
}

export function changeScreens(state: State, body: S['ScreenChange']) {
  const data = state.screens
  if (!body || !Number.isInteger(body.version) || body.version < 1 || body.version > 2147483647 ||
    !['create', 'update', 'delete', 'assign'].includes(body.action) || (body.name != null && typeof body.name !== 'string') ||
    (body.action !== 'create' && typeof body.id !== 'string') ||
    (body.action === 'assign' && (typeof body.projectId !== 'string' || typeof body.issueTypeId !== 'string'))) throw new ApiError(400, 'Invalid screen change.')
  if (data.version !== body.version) throw new ApiError(409, 'Reload the screens.')
  const { id, action, projectId, issueTypeId } = body
  const old = data.screens.find(s => s.id === id)
  if (action !== 'create' && !old && !(action === 'assign' && id === '')) throw notFound('The screen')
  switch (action) {
    case 'assign':
      if (!state.projects.some(p => p.id === projectId && can(state, 'BROWSE_PROJECTS', p.id))) throw notFound('The project')
      if (issueTypeId !== '' && !state.types.some(t => t.id === issueTypeId)) throw new ApiError(400, 'Unknown issue type.')
      data.assignments = data.assignments.filter(a => a.projectId !== projectId || a.issueTypeId !== issueTypeId)
      if (id) data.assignments.push({ id, projectId: projectId!, issueTypeId: issueTypeId! })
      break
    case 'delete': {
      const used = state.workflows.filter(w => w.transitions.some(t => t.transitionScreen?.parameters.screenId === id))
      if (used.length) throw new ApiError(409, 'First remove the screen from these workflows: ' + used.map(w => w.name).sort().join(', ') + '.')
      if (id === '1' || catalogue(state).assignments.some(a => a.id === id)) throw new ApiError(409, 'This screen is in use.')
      data.screens = data.screens.filter(s => s.id !== id)
      data.assignments = data.assignments.filter(a => a.id !== id)
      break
    }
    case 'create':
    case 'update': {
      const previous = action === 'update' ? old : undefined
      const name = (body.name ?? previous?.name)?.trim()
      if (!name || [...name].length > 255 || name.includes('\0') || data.screens.some(s => s !== previous && s.name.toLowerCase() === name.toLowerCase())) {
        throw new ApiError(400, '', { name: 'Choose another name.' })
      }
      const fields = body.fields ?? previous?.fields
      if (!Array.isArray(fields)) throw new ApiError(400, 'Supply the fields.')
      if (body.fields) {
        if (fields.some(f => !f || !active(state, f.key) || [f.create, f.edit, f.page, f.required].some(flag => typeof flag !== 'boolean')) ||
          new Set(fields.map(f => f.key)).size !== fields.length) throw new ApiError(400, 'Invalid fields.')
        previous?.fields.forEach((f, i) => { if (!active(state, f.key)) fields.splice(i, 0, f) })
      }
      if (previous) Object.assign(previous, { name, fields })
      else data.screens.push({ id: String(state.nextId++), name, fields })
      break
    }
    default: throw new ApiError(400, 'Unknown action.')
  }
  data.version++
}

export function screen(state: State, project: string, type: string, screenId?: string) {
  const assigned = (scope: string) => state.screens.assignments.find(a => a.projectId === project && a.issueTypeId === scope)?.id
  const versions = versionsOf(state, project)
  const isVersion = (key: string) => (versionFields as readonly string[]).includes(key)
  const id = screenId ?? assigned(type) ?? assigned('') ?? '1'
  return state.screens.screens.find(s => s.id === id)!.fields.filter(f => active(state, f.key) && (screenId || !forMoves.includes(f.key)))
    .filter(f => f.key !== 'components' || componentsOf(state, project).length)
    .filter(f => !isVersion(f.key) || versions.length).map(f => isVersion(f.key) && versions.every(v => v.archived) ? { ...f, required: false } : f).filter(f => {
    const custom = state.fields.find(c => c.id === f.key)
    return !custom || contextFor(custom, project, type)
  }).map(f => {
    const custom = state.fields.find(c => c.id === f.key)
    return custom ? { ...f, kind: custom.kind, name: custom.name } : f
  })
}

function content(n: unknown): boolean {
  if (!n || typeof n !== 'object') return false
  const node = n as { type?: string; text?: string; content?: unknown[] }
  return node.type === 'mention' || (typeof node.text === 'string' && !!node.text.trim()) || (Array.isArray(node.content) && node.content.some(content))
}

export function checkScreen(state: State, issue: MockIssue, before: MockIssue, input: Record<string, unknown>, creating: boolean, screenId?: string, comment?: Doc) {
  const fields = screen(state, issue.projectId, creating ? issue.typeId : before.typeId, screenId).filter(f => creating ? f.create : f.edit)
  const allowed = new Set(fields.map(f => f.key))
  if (!screenId) allowed.add('summary').add('issuetype').add('security')
  if (creating) allowed.add('project')
  const errors: Record<string, string> = {}
  for (const key of Object.keys(input)) if (!allowed.has(key)) errors[key] = 'This field is not on the form.'
  for (const { key, required } of fields) {
    if (!required || (!creating && !screenId && !(key in input))) continue
    if (key === 'resolution' && categoryOf(state, issue.statusId).key !== 'done') continue
    if (key === 'reporter' && !state.admins.has(state.me)) continue
    const v = key === 'timetracking' ? issue.original ?? issue.remaining : key === 'comment' ? comment : key === 'assignee' ? issue.assignee : key === 'resolution' && !(key in input) ? before.resolutionId : creating && key.startsWith('customfield_') ? issue.custom?.[key]?.[0] : !screenId || key in input ? input[key] : key === 'priority' ? issue.priorityId
      : key.startsWith('customfield_') ? issue.custom?.[key]?.[0] : issue[key as keyof MockIssue]
    if (v == null || (typeof v === 'string' && !v.trim()) || (Array.isArray(v) && !v.length)
      || (typeof v === 'object' && 'type' in v && v.type === 'doc' && !content(v))) {
      errors[key] = 'Enter a value for this required field.'
    }
  }
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
}
