import { canWatch, categoryOf, seesIssue, typesOf, type MockBoard, type MockChange, type MockIssue, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Context, Handlers } from './handlers.ts'
import { requireAccess } from './permissions.ts'
import { forgetIssueProperties } from './properties.ts'

type Find = (state: State, idOrKey: string) => MockIssue | undefined
type RecordChange = (state: State, issue: MockIssue, before: MockIssue) => void
const bad = (key: string, message: string) => new ApiError(400, '', { [key]: message })

export const levelOf = (state: State, type: string) => state.types.find((t) => t.id === type)?.level ?? 0
/** The parent that this person sees. */
export const parentOf = (state: State, issue: MockIssue) => issue.parent === undefined ? undefined : state.issues.find((i) => i.id === issue.parent && seesIssue(state, i))
export const subtasksOf = (state: State, issue: MockIssue) => state.issues.filter((i) => i.parent === issue.id && follows(state, i) && seesIssue(state, i))
/** Whether it is a sub-task with a parent, whose place it shares. */
export const follows = (state: State, issue: MockIssue) => issue.parent !== undefined && levelOf(state, issue.typeId) === -1

/** Sub-tasks go to the sprint, the backlog or the board with their parent. */
export function followParents(state: State) {
  for (const issue of state.issues) {
    const parent = follows(state, issue) && state.issues.find((i) => i.id === issue.parent)
    if (parent) Object.assign(issue, { sprintId: parent.sprintId, inBacklog: parent.inBacklog })
  }
}

/** An issue and the sub-tasks that move along with it. */
export const familyOf = (state: State, issue: MockIssue) => [issue, ...state.issues.filter((i) => i.parent === issue.id && follows(state, i))]

/** Takes the parent out of a request. Undefined if it has none, and '' if the issue should have none. */
export function takeParent(input: Record<string, unknown>, update: Record<string, unknown>) {
  if (!('parent' in input) && !('parent' in update)) return undefined
  let value = input.parent
  if ('parent' in update) {
    const operations = update.parent as { set?: unknown }[]
    if ('parent' in input || !Array.isArray(operations) || operations.length !== 1 || operations[0]!.set === undefined) throw bad('parent', 'Use one set operation.')
    value = operations[0]!.set
  }
  delete input.parent
  delete update.parent
  if (value === null) return ''
  const { id, key, none } = (typeof value === 'object' ? value : { id: 0 }) as Record<string, unknown>
  const named = id ?? key
  if (typeof value !== 'object' || (named === undefined && Object.keys(value).length && none !== true)) throw bad('parent', 'Choose a parent by its ID or key.')
  return String(named ?? '')
}

export function setParent(state: State, issue: MockIssue, before: MockIssue, name: string | undefined, creating: boolean, find: Find, record: RecordChange) {
  const level = levelOf(state, issue.typeId)
  const moved = !creating && level !== levelOf(state, before.typeId)
  if (name === undefined && !moved && !creating) return
  if (moved) {
    const children = state.issues.filter((i) => i.parent === before.id)
    const seen = children.filter((i) => seesIssue(state, i)).length
    if (seen) throw bad('issuetype', `Issues below this one: ${seen}.`)
    detach(state, children, record)
  }
  if (moved || name !== undefined) issue.parent = undefined
  if (name) {
    const parent = find(state, name)
    if (!parent) throw bad('parent', 'The issue was not found.')
    if (level === 1 || parent.id === issue.id || parent.projectId !== issue.projectId || levelOf(state, parent.typeId) !== level + 1) throw bad('parent', 'Choose another parent.')
    if (parent.archived) throw bad('parent', 'The parent is archived.')
    issue.parent = parent.id
  }
  if (level === -1 && !issue.parent) throw bad('parent', 'A sub-task needs a parent.')
}
function detach(state: State, children: MockIssue[], record: RecordChange) {
  for (const child of children) {
    const before = { ...child }
    child.parent = undefined
    child.updated = new Date().toISOString()
    record(state, child, before)
  }
}

/** One entry for the old parent and one for the new, because someone can see only one of them. */
export function parentChanges(state: State, before: MockIssue, issue: MockIssue): MockChange['items'] {
  if (before.parent === issue.parent) return []
  const key = (id: string) => state.issues.find((i) => i.id === id)?.key ?? ''
  return [
    ...(before.parent ? [{ field: 'parent', from: key(before.parent), to: '', fromId: before.parent, linked: before.parent }] : []),
    ...(issue.parent ? [{ field: 'parent', from: '', to: key(issue.parent), toId: issue.parent, linked: issue.parent }] : []),
  ]
}

export function deleteFamily(state: State, issue: MockIssue, agreed: boolean) {
  const subtasks = subtasksOf(state, issue)
  if (subtasks.length && !agreed) throw new ApiError(400, `Sub-tasks of this issue: ${subtasks.length}. To delete them too, send deleteSubtasks=true.`, { subtasks: String(subtasks.length) })
  for (const sub of subtasks) requireAccess(state, sub.projectId, 'DELETE_ISSUES', sub)
  const gone = new Set([issue, ...subtasks].map((i) => i.id))
  for (const i of [issue, ...subtasks]) forgetIssueProperties(state, i)
  state.issues = state.issues.filter((i) => !gone.has(i.id))
  state.issueLinks = state.issueLinks.filter((l) => !gone.has(l.source) && !gone.has(l.destination))
  for (const i of state.issues) if (i.parent && gone.has(i.parent)) i.parent = undefined
}

type Asked<Id extends 'getEpic' | 'getIssuesForEpicJSIS' | 'moveIssuesToEpic'> = Pick<Context<Id>, 'state' | 'params'>
export function epicHandlers(find: Find, record: RecordChange, boardOf: (c: Pick<Context<'getEpics'>, 'state' | 'params'>) => MockBoard, ranked: (state: State, project: string) => MockIssue[]) {
  function epicOf({ state, params }: Asked<'getEpic' | 'getIssuesForEpicJSIS' | 'moveIssuesToEpic'>) {
    const epic = find(state, params.epicIdOrKey!)
    if (!epic || levelOf(state, epic.typeId) !== 1) throw notFound('The epic')
    return epic
  }
  const present = (state: State, i: MockIssue, api: string) => ({
    id: Number(i.id), self: `${api.replace('/rest/api/3', '')}/rest/agile/1.0/epic/${i.id}`, name: i.summary, summary: i.summary, done: categoryOf(state, i.statusId).key === 'done',
  })
  function move(state: State, names: string[] | undefined, epic?: MockIssue) {
    if (!Array.isArray(names) || !names.length || names.length > 50) throw bad('issues', 'Send 1 to 50 IDs or keys of issues.')
    const issues = names.map((name) => {
      const issue = find(state, name)
      if (!issue) throw notFound('The issue')
      return issue
    })
    const project = epic?.projectId ?? issues[0]!.projectId
    if (new Set(issues).size !== issues.length || issues.some((i) => i.projectId !== project)) throw bad('issues', 'Choose distinct issues in the same project.')
    for (const issue of epic ? [epic, ...issues] : issues) requireAccess(state, project, 'EDIT_ISSUES', issue)
    if (issues.some((i) => levelOf(state, i.typeId))) throw bad('issues', 'Only issues that are neither epics nor sub-tasks can have an epic.')
    for (const issue of issues) {
      if (issue.parent === epic?.id) continue
      const before = { ...issue }
      issue.parent = epic?.id
      issue.updated = new Date().toISOString()
      record(state, issue, before)
    }
    return undefined
  }
  return {
    getHierarchy: ({ state, params }) => {
      const id = params.projectId!
      if (!/^\d+$/.test(id)) throw new ApiError(400, 'projectId must be a whole number.')
      if (!state.projects.some((p) => p.id === id && canWatch(state, id, state.me))) throw notFound('The project')
      const hierarchy = [{ level: 0, name: 'Base' }, { level: 1, name: 'Epic' }, { level: -1, name: 'Subtask' }].map((l) => ({
        ...l, issueTypes: typesOf(state, id).filter((t) => t.level === l.level).map((t) => ({ id: Number(t.id), name: t.name, avatarId: t.icon })),
      })).filter((l) => l.issueTypes.length)
      return { projectId: Number(id), hierarchy }
    },
    getEpics: (c) => {
      const { state, query } = c
      const { projectId } = boardOf(c)
      const done = query.get('done') ?? ''
      if (!['', 'true', 'false'].includes(done)) throw new ApiError(400, 'done must be true or false.')
      const all = ranked(state, projectId).filter((i) => levelOf(state, i.typeId) === 1 && !i.archived && seesIssue(state, i)).map((i) => present(state, i, c.view.api)).filter((e) => !done || String(e.done) === done)
      const startAt = Number(query.get('startAt') ?? 0), maxResults = Math.min(100, Number(query.get('maxResults') ?? 50))
      const values = all.slice(startAt, startAt + maxResults)
      return { values, startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length }
    },
    getEpic: (c) => present(c.state, epicOf(c), c.view.api),
    getIssuesForEpicJSIS: (c) => {
      const epic = epicOf(c)
      const all = ranked(c.state, epic.projectId).filter((i) => i.parent === epic.id && !i.archived && seesIssue(c.state, i))
      const start = Math.max(0, all.findIndex((i) => i.id === c.query.get('nextPageToken')) + 1)
      const size = Math.min(100, Number(c.query.get('maxResults') ?? 50))
      const issues = all.slice(start, start + size)
      const isLast = start + issues.length >= all.length
      const fields = c.query.getAll('fields').flatMap((f) => f.split(','))
      return { isLast, ...(!isLast && { nextPageToken: issues.at(-1)!.id }), issues: issues.map((i) => c.view.issue(i, fields)) }
    },
    moveIssuesToEpic: (c) => move(c.state, c.body.issues, epicOf(c)),
    removeIssuesFromEpic: ({ state, body }) => move(state, body.issues),
  } satisfies Partial<Handlers>
}
