import type { Schemas } from '../src/api/client'
import type { Context, Handlers } from './handlers.ts'
import type { MockIssue, State } from './data.ts'
import { canWatch, seesComment, seesIssue, statusCategories, typesOf } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { activeFields } from './fields.ts'
import { mockSearch, sanitize } from './jql.ts'
import { can, findProject } from './permissions.ts'
import { follows } from './parents.ts'
import { reference } from './suggestions.ts'
import { admin, columns, details, flow, flowOf, lookup, present, save, uses, write, type RecordChange } from './workflows.ts'

type Read = Pick<Context<'getChangeLogs'>, 'state' | 'view'>
export function historyOf(c: Read, issue: MockIssue) {
  const ids = new Set(activeFields(c.state).map(f => f.id))
  const changes = issue.changes.map(entry => ({
    ...entry, items: entry.items.filter(x => (!x.field.startsWith('customfield_') || ids.has(x.field))
      && (!x.linked || c.state.issues.some(i => i.id === x.linked && seesIssue(c.state, i)))),
  }))
  return changes.filter(x => x.items.length).map(c.view.change)
}

function archive(state: State, id: string) {
  const file = state.issues.filter(i => seesIssue(state, i)).flatMap(i => i.files).find(f => f.id === id)
  if (!file) throw notFound('The attachment')
  const invalid = new ApiError(409, 'Invalid ZIP directory.')
  const data = Buffer.from(file.data.buffer, file.data.byteOffset, file.data.byteLength)
  const end = data.lastIndexOf('PK\x05\x06')
  if (end < 0 || end + 22 > data.length || end + 22 + data.readUInt16LE(end + 20) !== data.length) throw invalid
  const count = data.readUInt16LE(end + 10), size = data.readUInt32LE(end + 12)
  let pos = data.readUInt32LE(end + 16)
  if (count > 1000 || size > 1 << 20 || pos + size !== end || data.readUInt32LE(end + 4) || count !== data.readUInt16LE(end + 8)) throw invalid
  const entries = Array.from({ length: count }, (_, entryIndex) => {
    if (pos + 46 > end || data.readUInt32LE(pos) !== 0x02014b50) throw invalid
    const length = data.readUInt16LE(pos + 28), size = data.readUInt32LE(pos + 24)
    if (!length || length > 1024 || pos + 46 + length > end || data.readUInt16LE(pos + 34) || size === 0xffffffff ||
      data.readUInt32LE(pos + 42) + 30 + data.readUInt32LE(pos + 20) > end - data.readUInt32LE(end + 12)) throw invalid
    const name = data.toString('utf8', pos + 46, pos + 46 + length)
    if (name.startsWith('/') || name.split('/').includes('..') || /[\\\0�]/.test(name)) throw invalid
    pos += 46 + length + data.readUInt16LE(pos + 30) + data.readUInt16LE(pos + 32)
    return { entryIndex, name, abbreviatedName: name.split('/').filter(Boolean).at(-1), size }
  })
  if (pos !== end) throw invalid
  return { file, entries }
}

function page(query: URLSearchParams, ids: string[]) {
  const start = Number(query.get('nextPageToken') ?? 0), size = Number(query.get('maxResults') ?? 50)
  if (!Number.isInteger(start) || start < 0 || !Number.isInteger(size) || size < 1 || size > 200) throw new ApiError(400, 'Invalid page.')
  return { values: ids.sort().slice(start, start + size).map(id => ({ id })), nextPageToken: start + size < ids.length ? String(start + size) : undefined }
}

function statusId(s: State, id: string) {
  if (!lookup(s, id)) throw notFound('The status')
  return id
}
const projects = (s: State) => s.projects.filter(p => canWatch(s, p.id, s.me))
const history = (s: State, id = '') => {
  admin(s)
  flow(s, id)
  return (s.workflowHistory.get(id) ?? []).filter(e => Date.parse(e.writtenAt) >= Date.now() - 365 * 86400000)
}

export function issueOperations(find: (s: State, key: string) => MockIssue | undefined, record: RecordChange) {
  function validate(state: State, payload: Schemas['WorkflowCreateRequest'] | Schemas['WorkflowUpdateRequest'], create: boolean, levels: string[] = []) {
    admin(state)
    if (!payload || levels.length > 2 || levels.some(l => l !== 'ERROR' && l !== 'WARNING')) throw new ApiError(400)
    try {
      save(structuredClone(state), payload, create, record)
      return { errors: [] }
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (levels.length && !levels.includes('ERROR')) return { errors: [] }
      return { errors: [{ level: 'ERROR' as const, message: e.message }] }
    }
  }
  return {
    expandAttachmentForMachines: ({ state, params }) => {
      const { entries } = archive(state, params.id!)
      return { entries, totalEntryCount: entries.length }
    },
    expandAttachmentForHumans: ({ state, params }) => {
      const { entries, file } = archive(state, params.id!)
      return { id: Number(file.id), name: file.name, mediaType: file.type, totalEntryCount: entries.length,
        entries: entries.map(e => ({ index: e.entryIndex, path: e.name, label: e.abbreviatedName, size: e.size + ' B' })) }
    },
    getCommentsByIds: ({ state, view, body }) => {
      if (!Array.isArray(body.ids) || !body.ids.length || body.ids.length > 1000) throw new ApiError(400, 'Invalid comment IDs.')
      const values = state.issues.filter(i => seesIssue(state, i)).flatMap(i => i.comments.filter(x => body.ids.includes(Number(x.id)) && seesComment(state, i, x)).map(x => view.comment(i, x)))
      values.sort((a, b) => Number(a.id) - Number(b.id))
      return { values, startAt: 0, total: values.length, maxResults: 1000, isLast: true }
    },
    getChangeLogsByIds: c => {
      const i = find(c.state, c.params.issueIdOrKey!)
      if (!i) throw notFound('The issue')
      if (!Array.isArray(c.body.changelogIds)) throw new ApiError(400)
      const histories = historyOf(c, i).filter(h => c.body.changelogIds.includes(Number(h.id)))
      return { histories, startAt: 0, total: histories.length, maxResults: histories.length }
    },
    getBulkChangelogs: c => {
      const { issueIdsOrKeys, fieldIds, maxResults = 1000, nextPageToken } = c.body
      const start = Number(nextPageToken ?? 0), end = start + maxResults
      if ([...(issueIdsOrKeys ?? []), ...(fieldIds ?? [])].some(key => !key.trim() || key.includes('\0'))) throw new ApiError(400)
      if (!issueIdsOrKeys?.length || issueIdsOrKeys.length > 1000 || (fieldIds?.length ?? 0) > 10 || maxResults < 1 || maxResults > 10000 || !Number.isInteger(start) || start < 0) throw new ApiError(400, 'Invalid request.')
      const all = [...new Set(issueIdsOrKeys.map(key => find(c.state, key)))].flatMap(i => i ? historyOf(c, i)
        .filter(h => !fieldIds?.length || h.items?.some(x => fieldIds.includes(x.fieldId!))).map(h => ({ id: i.id, h })) : [])
      all.sort((a, b) => a.h.created!.localeCompare(b.h.created!) || Number(a.id) - Number(b.id) || Number(a.h.id) - Number(b.h.id))
      const groups = new Map<string, typeof all>()
      for (const entry of all.slice(start, end)) {
        if (!groups.has(entry.id)) groups.set(entry.id, [])
        groups.get(entry.id)!.push(entry)
      }
      return { issueChangeLogs: [...groups].map(([issueId, list]) => ({ issueId, changeHistories: list.map(e => e.h) })), nextPageToken: end < all.length ? String(end) : undefined }
    },
    getAutoCompletePost: ({ state }) => reference(state),
    matchIssues: ({ state, body }) => {
      if (!body.jqls?.length || body.jqls.length > 10 || !body.issueIds || body.issueIds.length > 50 || body.jqls.some(q => q.includes('\0'))) throw new ApiError(400, 'Invalid request.')
      return { matches: body.jqls.map(q => {
        try {
          const matchedIssues = mockSearch(state, q).map(i => Number(i.id)).filter(id => body.issueIds.includes(id)).sort((a, b) => a - b)
          return { matchedIssues, errors: [] }
        } catch (e) {
          if (!(e instanceof ApiError)) throw e
          return { matchedIssues: [], errors: [e.message] }
        }
      }) }
    },
    getIssuePickerResource: ({ state, query }) => {
      for (const key of ['showSubTasks', 'showSubTaskParent']) if (!['true', 'false', ''].includes(query.get(key) ?? '')) throw new ApiError(400)
      const current = find(state, query.get('currentIssueKey') ?? ''), text = query.get('query')?.toLowerCase() ?? ''
      const [prefix, number] = text.split('-')
      const rank = (i: MockIssue) => i.key.toLowerCase() === text ? 0 : i.key.toLowerCase().startsWith(text) ? 1 : 2
      const issues = mockSearch(state, query.get('currentJQL') ?? '').filter(i => {
        if (i === current || (query.get('currentProjectId') && i.projectId !== query.get('currentProjectId'))) return false
        if (query.get('showSubTasks') === 'false' && follows(state, i)) return false
        if (query.get('showSubTaskParent') === 'false' && current && follows(state, current) && i.id === current.parent) return false
        if ((i.key + ' ' + i.summary).toLowerCase().includes(text)) return true
        return number !== undefined && i.key.split('-')[1]!.startsWith(number) &&
          state.projects.some(p => p.id === i.projectId && p.formerKeys?.includes(prefix!.toUpperCase()))
      }).sort((a, b) => rank(a) - rank(b) || b.updated.localeCompare(a.updated) || Number(b.id) - Number(a.id))
        .slice(0, 20).map(i => ({ id: Number(i.id), key: i.key, keyHtml: i.key, summaryText: i.summary,
          summary: i.summary.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;') }))
      return { sections: [{ id: 'current', issues }] }
    },
    sanitiseJqlQueries: ({ state, body }) => {
      if (!body.queries?.length || body.queries.length > 20) throw new ApiError(400, 'Invalid request.')
      const seen = new Set<string>()
      return { queries: body.queries.map(({ accountId, query }) => {
        const key = JSON.stringify([accountId, query])
        if (!query?.trim() || seen.has(key) || [...(accountId ?? '')].length > 128 || (query + accountId).includes('\0')) throw new ApiError(400)
        seen.add(key)
        if (accountId != null && accountId !== state.me) admin(state)
        try {
          const sanitizedQuery = sanitize(state, query, accountId ?? '')
          return { accountId, initialQuery: query, sanitizedQuery }
        } catch (e) {
          if (!(e instanceof ApiError)) throw e
          return { accountId, initialQuery: query, sanitizedQuery: null, errors: { errorMessages: ['Invalid query.'] } }
        }
      }) }
    },
    getStatus: ({ state, view, params }) => {
      const name = params.idOrName!
      const s = lookup(state, name) ?? state.statuses.find(x => x.name.toLowerCase() === name.toLowerCase())
      if (!s || !projects(state).some(p => columns(state, p.id).includes(s))) throw notFound('The status')
      return view.status(s.id)
    },
    getStatusCategory: ({ view, params }) => {
      const c = statusCategories.find(x => String(x.id) === params.idOrKey || x.key === params.idOrKey)
      if (!c) throw notFound('The category')
      return view.category(c.id)
    },
    getStatusesByName: ({ state, query }) => {
      const names = query.getAll('name').map(n => n.toLowerCase())
      if (!names.length || names.length > 50 || names.includes('')) throw new ApiError(400, 'Send names.')
      const all = query.has('projectId') ? columns(state, findProject(state, query.get('projectId')).id) : state.statuses
      return all.filter(s => names.includes(s.name.toLowerCase())).map(present)
    },
    getProjectUsagesForStatus: ({ state, query, params }) => {
      const id = statusId(state, params.statusId!)
      return { statusId: id, projects: page(query, projects(state).filter(p => columns(state, p.id).some(x => x.id === id)).map(p => p.id)) }
    },
    getProjectIssueTypeUsagesForStatus: ({ state, query, params }) => {
      const projectId = findProject(state, params.projectId).id, id = statusId(state, params.statusId!)
      return { statusId: id, projectId, issueTypes: page(query, typesOf(state, projectId).filter(t => flowOf(state, projectId, t.id).statuses.some(x => x.statusReference === id)).map(t => t.id)) }
    },
    getWorkflowUsagesForStatus: ({ state, query, params }) => {
      admin(state)
      const id = statusId(state, params.statusId!)
      return { statusId: id, workflows: page(query, state.workflows.filter(f => f.statuses.some(x => x.statusReference === id)).map(f => f.id)) }
    },
    getProjectUsagesForWorkflow: ({ state, query, params }) => {
      admin(state)
      const f = flow(state, params.workflowId!)
      return { workflowId: f.id, projects: page(query, projects(state).filter(p => uses(state, p.id, f)).map(p => p.id)) }
    },
    getWorkflowProjectIssueTypeUsages: ({ state, query, params }) => {
      const projectId = findProject(state, params.projectId).id
      admin(state)
      const f = flow(state, params.workflowId!)
      return { workflowId: f.id, projectId, issueTypes: page(query, typesOf(state, projectId).filter(t => flowOf(state, projectId, t.id) === f).map(t => t.id)) }
    },
    getWorkflowSchemeUsagesForWorkflow: ({ state, query, params }) => {
      admin(state)
      const f = flow(state, params.workflowId!)
      return { workflowId: f.id, workflowSchemes: page(query, state.workflowSchemes.filter(x => x.flow === f.id || Object.values(x.types).includes(f.id)).map(x => x.id)) }
    },
    listWorkflowHistory: ({ state, body }) => ({ entries: history(state, body.workflowId).map(e => ({
      workflowId: body.workflowId, workflowVersion: e.version, isIntermediate: false, writtenAt: e.writtenAt,
    })) }),
    readWorkflowFromHistory: ({ state, body }) => {
      const item = history(state, body.workflowId).find(e => e.version === body.version)
      if (!item) throw notFound('The version')
      return item.document
    },
    copyWorkflow: ({ state, body }) => write(state, s => {
      const f = flow(s, body.workflowId)
      return save(s, { workflows: [{ name: body.workflowName, description: body.description,
        statuses: f.statuses.map(x => ({ ...x, properties: {} })), transitions: f.transitions as Schemas['TransitionUpdateDTO'][] }] }, true, record)
    }),
    validateCreateWorkflows: ({ state, body }) => validate(state, body.payload, true, body.validationOptions?.levels),
    validateUpdateWorkflows: ({ state, body }) => validate(state, body.payload, false, body.validationOptions?.levels),
    readWorkflowPreviews: ({ state, body }) => {
      const { projectId, workflowIds = [], workflowNames = [], issueTypeIds = [] } = body
      findProject(state, projectId)
      if (!can(state, 'ADMINISTER_PROJECTS', projectId)) throw new ApiError(403)
      if (Math.max(workflowIds.length, workflowNames.length, issueTypeIds.length) > 25 || !(workflowIds.length + workflowNames.length + issueTypeIds.length)) throw new ApiError(400)
      const selected = typesOf(state, projectId).flatMap(t => {
        const f = flowOf(state, projectId, t.id)
        return workflowIds.includes(f.id) || workflowNames.includes(f.name) || issueTypeIds.includes(t.id) ? [f] : []
      })
      if (!selected.length) throw notFound('The workflow')
      const { workflows, statuses } = details(state, [...new Set(selected)])
      return { statuses, workflows: workflows.map(({ isEditable, transitions, ...rest }) => ({ ...rest,
        transitions: transitions.map(({ id, name, type, links, toStatusReference }) => ({ id, name, type, links, toStatusReference })),
      })) }
    },
    workflowCapabilities: ({ state, query }) => {
      admin(state)
      if (query.has('workflowId') && (query.has('projectId') || query.has('issueTypeId'))) throw new ApiError(400)
      if (query.has('workflowId')) flow(state, query.get('workflowId')!)
      else {
        if (!query.get('projectId') || !query.get('issueTypeId')) throw new ApiError(400)
        const p = findProject(state, query.get('projectId'))
        if (!typesOf(state, p.id).some(t => t.id === query.get('issueTypeId'))) throw notFound('The type')
      }
      const rules = [
        ['system:restrict-issue-transition', 'Restrict transition', 'Condition'],
        ['system:change-assignee', 'Change assignee', 'Function'],
        ['system:update-field', 'Update field', 'Function'],
        ['system:transition-screen', 'Show screen', 'Screen'],
      ] as const
      return { editorScope: 'GLOBAL', projectTypes: ['software'], systemRules: rules.map(([ruleKey, name, ruleType]) =>
        ({ name, description: name, ruleKey, ruleType, isVisible: true, incompatibleRuleKeys: [], isAvailableForInitialTransition: ruleType === 'Function' })) }
    },
  } satisfies Partial<Handlers>
}
