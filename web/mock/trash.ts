import { categoryOf } from './data.ts'
import type { MockComponent } from './components.ts'
import type { MockVersion } from './versions.ts'
import type { Handlers } from './handlers.ts'
import type { MockBoard, MockIssue, MockProject, MockSprint, State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import { unarchiveProject } from './archive.ts'
import { can } from './permissions.ts'
import { flowOf } from './workflows.ts'
import { settle } from './resolutions.ts'
import { forgetProjectProperties } from './properties.ts'

export type Trashed = { project: MockProject; issues: MockIssue[]; boards: MockBoard[]; sprints: MockSprint[]; components: MockComponent[]; versions: MockVersion[]; by: string; date: string }

export const keyTaken = (state: State, key: unknown, except?: string) =>
  state.projects.some((p) => p.id !== except && (p.key === key || p.formerKeys?.includes(String(key))))

/** Takes a project and what belongs to it away. */
export function trash(state: State, project: MockProject): Trashed {
  const mine = (x: { projectId: string }) => x.projectId === project.id
  const others = (x: { projectId: string }) => !mine(x)
  const found = {
    project, issues: state.issues.filter(mine), boards: state.boards.filter(mine), sprints: state.sprints.filter(mine),
    components: state.components.filter(mine),
    versions: state.versions.filter(mine),
    by: state.me, date: new Date().toISOString(),
  }
  state.projects = state.projects.filter((p) => p !== project)
  state.issues = state.issues.filter(others)
  state.boards = state.boards.filter(others)
  state.sprints = state.sprints.filter(others)
  state.components = state.components.filter(others)
  state.versions = state.versions.filter(others)
  return found
}

/** Its rules go too. Fields that were only in a project that is gone for good don't come to the others. */
export function forgetProject(state: State, project: string) {
  state.rules = state.rules.filter((r) => r.projectId !== project)
  state.projectPrioritySchemes.delete(project)
  state.fieldLists.projects.delete(project)
  for (const c of state.fields.flatMap((f) => f.contexts)) c.projects &&= c.projects.filter((id) => id !== project)
}

/** Deletes a project in the trash for good. */
export function purge(state: State, id: unknown) {
  if (!can(state, 'ADMINISTER') || !state.trash.some((x) => x.project.id === id)) throw notFound('The project')
  forgetProjectProperties(state, state.trash.find((x) => x.project.id === id)!)
  state.trash = state.trash.filter((x) => x.project.id !== id)
  forgetProject(state, id as string)
}

// Unlike the server, the mock lets people delete what a project in the trash
// uses, apart from permission schemes, issue types, resolutions and issue statuses.
function restore(state: State, idOrKey: unknown, wanted?: string) {
  if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only server administrators can restore projects.')
  const found = state.trash.filter((x) => x.project.id === idOrKey || x.project.key === idOrKey)
  const [item] = found
  if (!item) throw notFound('The project')
  if (found.length > 1) throw new ApiError(409, 'Several projects in the trash had this key. Use the ID.')
  const { project } = item
  const key = wanted ?? project.key
  if (!/^[A-Z][A-Z0-9]{1,9}$/.test(key)) throw new ApiError(400, '', { projectKey: 'Use 2 to 10 capital letters or digits, starting with a letter.' })
  if (keyTaken(state, key)) throw new ApiError(400, '', { projectKey: 'Another project uses this key.' })
  const had = [...(project.formerKeys ?? []), project.key].filter((k) => k !== key)
  const lostKeys = had.filter((k) => keyTaken(state, k)).sort()
  project.formerKeys = had.filter((k) => !lostKeys.includes(k))
  project.key = key
  state.trash = state.trash.filter((x) => x !== item)
  state.projects.push(project)
  state.issues.push(...item.issues)
  state.boards.push(...item.boards)
  state.sprints.push(...item.sprints)
  state.components.push(...item.components)
  state.versions.push(...item.versions)
  const name = (id: string) => state.statuses.find((s) => s.id === id)?.name ?? id
  const counts = new Map<string, number>()
  for (const issue of item.issues) {
    issue.key = issue.key.replace(/^[^-]+/, key)
    const flow = flowOf(state, project.id, issue.typeId)
    if (!flow.statuses.some((s) => s.statusReference === issue.statusId)) {
      const to = flow.statuses.find(x => categoryOf(state, x.statusReference).key === categoryOf(state, issue.statusId).key)?.statusReference ?? flow.transitions.find(t => t.type === 'INITIAL')!.toStatusReference
      const pair = issue.statusId + '/' + to
      counts.set(pair, (counts.get(pair) ?? 0) + 1)
      issue.statusId = to
    }
    settle(state, issue)
  }
  const statuses = [...counts].map(([pair, issues]) => ({ from: name(pair.split('/')[0]!), to: name(pair.split('/')[1]!), issues }))
  return { project, answer: { id: project.id, key, lostKeys, statuses, leftBacklog: 0 } }
}

export const trashHandlers = {
  restore: ({ state, view, params }) => view.project(unarchiveProject(state, params.projectIdOrKey) ?? restore(state, params.projectIdOrKey).project),
  restoreProject: ({ state, params, body }) => restore(state, params.projectIdOrKey, body.key).answer,
} satisfies Partial<Handlers>
