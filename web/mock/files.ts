import type { MockIssue, MockProject, State } from './data.ts'
import { ApiError } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { can, findProject } from './permissions.ts'

/** What the files on these issues use, in bytes. */
const size = (issues: MockIssue[]) => issues.reduce((sum, issue) => sum + issue.files.reduce((n, f) => n + f.data.length, 0), 0)
const used = (state: State, project: string) => size(state.issues.filter((i) => i.projectId === project))

/** How many more bytes the files of a project may use. Undefined if nothing limits them. */
export function room(state: State, project: string) {
  const limit = state.fileLimits.get(project) ?? state.fileLimit
  return limit === null ? undefined : Math.max(limit - used(state, project), 0)
}

function administer(state: State) {
  if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only server administrators can see and change the limits for files.')
}
function limitIn({ limit }: { limit?: unknown }) {
  if (limit === null || Number.isSafeInteger(limit) && (limit as number) >= 0) return limit as number | null
  throw new ApiError(400, '', { limit: 'Send the limit as a whole number of bytes that isn’t negative, or null for none.' })
}

export const fileHandlers = {
  getFileLimits: ({ state }) => {
    administer(state)
    const row = (p: MockProject, deleted: boolean, issues: MockIssue[]) =>
      ({ id: p.id, key: p.key, name: p.name, deleted, used: size(issues), limit: state.fileLimits.get(p.id) ?? null })
    const projects = [
      ...state.projects.map((p) => row(p, false, state.issues.filter((i) => i.projectId === p.id))),
      ...state.trash.map((x) => row(x.project, true, x.issues)),
    ]
    return { defaultLimit: state.fileLimit, projects: projects.sort((a, b) => a.key.localeCompare(b.key) || Number(a.id) - Number(b.id)) }
  },
  setDefaultFileLimit: ({ state, body }) => {
    administer(state)
    state.fileLimit = limitIn(body)
    return undefined
  },
  getProjectFileUse: ({ state, params }) => {
    const { id } = findProject(state, params.projectIdOrKey)
    if (!can(state, 'ADMINISTER_PROJECTS', id)) throw new ApiError(403, 'Only people who can manage the project can see what its files use.')
    const own = state.fileLimits.get(id)
    return { used: used(state, id), limit: own ?? state.fileLimit, own: own !== undefined }
  },
  setProjectFileLimit: ({ state, params, body }) => {
    administer(state)
    const limit = limitIn(body)
    const { id } = findProject(state, params.projectIdOrKey)
    if (limit === null) state.fileLimits.delete(id)
    else state.fileLimits.set(id, limit)
    return undefined
  },
} satisfies Partial<Handlers>
