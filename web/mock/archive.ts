import type { components } from '../src/api/schema'
import { categoryOf, seesIssue, type MockIssue, type MockProject, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context, Handlers } from './handlers.ts'
import { mockSearch } from './jql.ts'
import { familyOf, follows } from './parents.ts'
import { can, findProject } from './permissions.ts'

type S = components['schemas']
type Find = (state: State, idOrKey: string) => MockIssue | undefined
type RecordChange = (state: State, issue: MockIssue, before: MockIssue) => void

/** Like permission checks for changes, but also in what is archived. */
function requireManager(state: State, project: string) {
  if (!mayManage(state, project)) throw new ApiError(403, 'You don’t have permission to make this change.')
}
const mayManage = (state: State, project: string) => can(state, 'ADMINISTER_PROJECTS', project, state.me, undefined, true)
const mark = (state: State) => ({ by: state.me, date: new Date().toISOString() })

/** Brings an archived project back, if there is one that this person sees. */
export function unarchiveProject(state: State, idOrKey: unknown): MockProject | undefined {
  let p
  try {
    p = findProject(state, idOrKey)
  } catch {
    return
  }
  if (!p.archived) return
  requireManager(state, p.id)
  p.archived = undefined
  return p
}

/** What an archived issue says about that. */
export function archiveOf(state: State, issue: MockIssue, view: Context<'getIssue'>['view']) {
  const project = state.projects.find((p) => p.id === issue.projectId)!.archived
  const found = project ?? issue.archived
  if (!found) return {}
  const withParent = !project && follows(state, issue)
  return { archive: {
    at: found.date, by: view.user(state.users.find((u) => u.accountId === found.by)!), project: !!project, withParent,
    canRestore: !withParent && mayManage(state, issue.projectId),
  } }
}

const reasons = {
  subtask: ['issueIsSubtask', 'A sub-task is archived and comes back with its parent.'],
  project: ['issuesInArchivedProjects', 'The project is archived. Bring back the project first.'],
  permission: ['userDoesNotHavePermission', 'You don’t have permission to make this change.'],
  missing: ['issuesNotFound', 'The issue was not found.'],
} as const
type Reason = keyof typeof reasons

export function archiveHandlers(find: Find, record: RecordChange, toTheEnd: (state: State, issues: MockIssue[]) => void, submit: (c: Context<'submitBulkArchive'>, ids: string[], apply: (c: Pick<Context<'getIssue'>, 'state' | 'params'>) => void) => { taskId: string }) {
  /** Returns how many issues changed, or why none did. */
  function change(state: State, name: string, away: boolean): number | Reason {
    const issue = find(state, name)
    if (!issue) return 'missing'
    if (!mayManage(state, issue.projectId)) return 'permission'
    if (state.projects.some((p) => p.id === issue.projectId && p.archived)) return 'project'
    if (!!issue.archived === away) return 0
    if (follows(state, issue)) return 'subtask'
    const family = familyOf(state, issue)
    if (!away) toTheEnd(state, family)
    for (const one of family) {
      const before = { ...one }
      one.archived = away ? mark(state) : undefined
      one.sprintId = undefined
      if (!away) one.inBacklog = categoryOf(state, issue.statusId).key === 'new'
      one.updated = new Date().toISOString()
      record(state, one, before)
    }
    return family.filter((i) => seesIssue(state, i)).length
  }
  function several({ state, body }: Context<'archiveIssues' | 'unarchiveIssues'>, away: boolean): S['IssueArchivalSyncResponse'] {
    const names = body.issueIdsOrKeys ?? []
    if (names.length > 1000) throw new ApiError(412, 'Send at most 1000 issues.')
    if (!names.length || names.some((n) => typeof n !== 'string' || !n.trim())) throw new ApiError(400, 'Send the IDs or keys of issues.')
    let numberOfIssuesUpdated = 0, worked = false
    const errors: Record<string, { count: number; issueIdsOrKeys: string[]; message: string }> = {}
    // Sub-tasks last, so that they have nothing left to do after their parents.
    const last = (name: string) => { const i = find(state, name); return i && follows(state, i) ? 1 : 0 }
    for (const name of [...new Set(names)].sort((a, b) => last(a) - last(b))) {
      const result = change(state, name, away)
      if (typeof result === 'number') {
        numberOfIssuesUpdated += result
        worked = true
        continue
      }
      const [key, message] = reasons[result]
      const e = errors[key] ??= { count: 0, issueIdsOrKeys: [], message }
      e.count = e.issueIdsOrKeys.push(name)
    }
    if (!worked) {
      if (Object.keys(errors).join() === reasons.permission[0]) throw new ApiError(403, reasons.permission[1])
      throw new ApiError(400, 'None of these issues can be used. They don’t exist, are sub-tasks or are in archived projects.')
    }
    return { errors, numberOfIssuesUpdated }
  }
  const job = (c: Context<'submitBulkArchive'>, ids: string[]) => submit(c, ids, ({ state, params }) => {
    const result = change(state, params.issueIdOrKey!, true)
    if (result === 'missing') throw notFound('The issue')
    if (result === 'permission') throw new ApiError(403)
    if (typeof result === 'string') throw new ApiError(409, result === 'subtask' ? 'withParent' : 'archived')
  })
  return {
    archiveIssues: (c) => several(c, true),
    unarchiveIssues: (c) => several(c, false),
    archiveIssuesAsync: (c) => {
      const jql = c.body.jql?.trim()
      const found = jql ? mockSearch(c.state, jql) : []
      if (!found.length) throw new ApiError(400, 'The query finds no issues.')
      return `${c.view.api}/task/${job(c as unknown as Context<'submitBulkArchive'>, found.map((i) => i.id)).taskId}`
    },
    submitBulkArchive: (c) => job(c, c.body.selectedIssueIdsOrKeys),
    archiveProject: ({ state, params }) => {
      const p = findProject(state, params.projectIdOrKey)
      requireManager(state, p.id)
      p.archived ??= mark(state)
      return undefined
    },
    getArchivedIssues: ({ state, view, params, query }) => {
      const p = findProject(state, params.projectIdOrKey)
      const text = (query.get('query') ?? '').toLowerCase()
      const all = state.issues.filter((i) => i.projectId === p.id && i.archived && seesIssue(state, i) && `${i.key} ${i.summary}`.toLowerCase().includes(text))
        .sort((a, b) => b.archived!.date.localeCompare(a.archived!.date) || Number(b.id) - Number(a.id))
      const startAt = Number(query.get('startAt') ?? 0), maxResults = Math.min(100, Number(query.get('maxResults') ?? 50))
      return {
        startAt, maxResults, total: all.length, canRestore: !p.archived && mayManage(state, p.id),
        values: all.slice(startAt, startAt + maxResults).map((i) => ({
          id: i.id, key: i.key, summary: i.summary, issueType: view.issueType(i.typeId), at: i.archived!.date,
          by: view.user(state.users.find((u) => u.accountId === i.archived!.by)!), withParent: follows(state, i),
        })),
      }
    },
  } satisfies Partial<Handlers>
}
