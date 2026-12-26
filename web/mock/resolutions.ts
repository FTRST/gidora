import { categoryOf, type MockIssue, type MockResolution, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'

type RecordChange = (state: State, issue: MockIssue, before: MockIssue) => void
type Operations = 'searchResolutions' | 'getResolution' | 'createResolution' | 'updateResolution' | 'deleteResolution' | 'setDefaultResolution' | 'moveResolutions'

export const resolutionOf = (state: State, issue: MockIssue) => state.resolutions.find((r) => r.id === issue.resolutionId)

/** Makes the resolution follow the status: finished issues have one and others don't. */
export function settle(state: State, issue: MockIssue) {
  if (categoryOf(state, issue.statusId).key !== 'done') issue.resolutionId = undefined
  else issue.resolutionId ??= state.resolutions.find((r) => r.default)!.id
}

export const presentResolution = (api: string, r?: MockResolution) =>
  r ? { self: `${api}/resolution/${r.id}`, id: r.id, name: r.name, description: r.description } : null

function find(state: State, id: unknown) {
  const found = state.resolutions.find((r) => r.id === id)
  if (!found) throw notFound('The resolution')
  return found
}

type Page = <T>(query: URLSearchParams, all: T[]) => { values: T[]; startAt: number; maxResults: number; total: number; isLast: boolean }

export function resolutionHandlers(admin: (state: State) => void, page: Page, record: RecordChange): Pick<Handlers, Operations> {
  function read(state: State, body: { name?: unknown; description?: unknown }, id?: string) {
    const name = typeof body?.name === 'string' ? body.name.trim() : ''
    if (Object.keys(body ?? {}).some((key) => !['name', 'description'].includes(key))) throw new ApiError(400, 'Unsupported field.')
    if (!name || [...name].length > 60 || state.resolutions.some((r) => r.id !== id && r.name.toLowerCase() === name.toLowerCase())) {
      throw new ApiError(400, '', { name: 'Choose another name.' })
    }
    const { description } = body
    if (description !== undefined && (typeof description !== 'string' || [...description].length > 255)) throw new ApiError(400, '', { description: 'Use 255 characters or fewer.' })
    return { name, ...(description !== undefined && { description: description.trim() }) }
  }
  return {
    searchResolutions: ({ state, view, query }) => page(query, state.resolutions
      .filter((r) => (!query.has('id') || query.getAll('id').includes(r.id)) && (query.get('onlyDefault') !== 'true' || r.default))
      .map((r) => ({ ...presentResolution(view.api, r)!, default: r.default }))),
    getResolution: ({ state, view, params }) => presentResolution(view.api, find(state, params.id))!,
    createResolution: ({ state, body }) => {
      admin(state)
      const created = { id: String(state.nextId++), description: '', default: false, ...read(state, body) }
      state.resolutions.push(created)
      return { id: created.id }
    },
    updateResolution: ({ state, params, body }) => {
      admin(state)
      const found = find(state, params.id)
      Object.assign(found, read(state, body, found.id))
      return undefined
    },
    setDefaultResolution: ({ state, body }) => {
      admin(state)
      if (!body?.id) throw new ApiError(400, '', { id: 'Choose a resolution.' })
      const next = find(state, body.id)
      for (const r of state.resolutions) r.default = r === next
      return undefined
    },
    moveResolutions: ({ state, body }) => {
      admin(state)
      const { ids, after, position } = body ?? {}
      if (!Array.isArray(ids) || !ids.length || new Set(ids).size !== ids.length || (after === undefined) === (position === undefined)
        || (after !== undefined && ids.includes(after)) || (position !== undefined && !['First', 'Last'].includes(position))) throw new ApiError(400, 'Send ids, and either after or position.')
      const moved = ids.map((id) => find(state, id))
      const rest = state.resolutions.filter((r) => !moved.includes(r))
      const at = after !== undefined ? rest.indexOf(find(state, after)) + 1 : position === 'First' ? 0 : rest.length
      rest.splice(at, 0, ...moved)
      state.resolutions = rest
      return undefined
    },
    deleteResolution: ({ state, params, query, view }) => {
      admin(state)
      const old = find(state, params.id)
      const next = state.resolutions.find((r) => r.id === query.get('replaceWith'))
      if (!next || next === old) throw new ApiError(400, '', { replaceWith: 'Choose another resolution.' })
      const trash = state.trash.filter((x) => x.issues.some((i) => i.resolutionId === old.id))
      if (trash.length) throw new ApiError(409, '', { trash: trash.map((x) => x.project.key).sort().join(', ') })
      for (const issue of state.issues.filter((i) => i.resolutionId === old.id)) {
        const before = { ...issue }
        issue.resolutionId = next.id
        issue.updated = new Date().toISOString()
        record(state, issue, before)
      }
      next.default ||= old.default
      state.resolutions = state.resolutions.filter((r) => r !== old)
      const time = Date.now()
      return { id: old.id, self: `${view.api}/resolution/${old.id}`, status: 'COMPLETE' as const, progress: 100, submitted: time, lastUpdate: time, finished: time, elapsedRuntime: 0, submittedBy: 0 }
    },
  }
}
