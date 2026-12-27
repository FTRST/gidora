import type { components } from '../src/api/schema'
import { chooseList } from './components.ts'
import { canWatch, categoryOf, seesIssue, type MockChange, type MockIssue, type MockProject, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { findProject, requireAccess } from './permissions.ts'

type Schemas = components['schemas']
/** The versions of a project are in its order. */
export type MockVersion = { id: string; projectId: string; name: string; description: string; start: string; release: string; released: boolean; archived: boolean }
type Operations = 'createVersion' | 'getVersion' | 'updateVersion' | 'moveVersion' | 'mergeVersions' | 'deleteAndReplaceVersion' | 'getVersionRelatedIssues'
  | 'getVersionUnresolvedIssues' | 'getProjectVersionsPaginated' | 'getProjectVersions' | 'getAllVersions'

export const versionFields = ['versions', 'fixVersions'] as const
type Field = typeof versionFields[number]
const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
export const versionsOf = (state: State, project: string) => state.versions.filter((v) => v.projectId === project)
export const visibleVersions = (state: State) => state.versions.filter((v) => canWatch(state, v.projectId, state.me))
/** Several projects can use the same name. An ID wins over names. */
export function versionIds(state: State, value: string) {
  const known = visibleVersions(state)
  return known.some((v) => v.id === value) ? [value] : known.filter((v) => same(v.name, value)).map((v) => v.id)
}

/** The functions of JQL: whether they stand for a list, and what they give for the versions of a project. */
export const versionFunctions: Record<string, { name: string; list: boolean; pick: (all: MockVersion[]) => MockVersion[] }> = Object.fromEntries([
  { name: 'releasedVersions', list: true, pick: (all: MockVersion[]) => all.filter((v) => v.released) },
  { name: 'unreleasedVersions', list: true, pick: (all: MockVersion[]) => all.filter((v) => !v.released) },
  { name: 'latestReleasedVersion', list: false, pick: (all: MockVersion[]) => all.filter((v) => v.released).slice(-1) },
  { name: 'earliestUnreleasedVersion', list: false, pick: (all: MockVersion[]) => all.filter((v) => !v.released).slice(0, 1) },
].map((f) => [f.name.toLowerCase(), f]))
/** Undefined for a project that the person can't see. */
export function functionVersions(state: State, name: string, project?: string) {
  const known = (p: MockProject) => canWatch(state, p.id, state.me) && (!project || [p.id, p.key, p.name, ...(p.formerKeys ?? [])].some((v) => same(v, project)))
  const projects = state.projects.filter(known)
  if (project && !projects.length) return
  return projects.flatMap((p) => versionFunctions[name.toLowerCase()]!.pick(versionsOf(state, p.id).filter((v) => !v.archived))).map((v) => v.id)
}

/** What issues say about a version. */
export const shortVersion = (api: string, { id, name, description, archived, released, release }: MockVersion): Schemas['Version'] =>
  ({ self: `${api}/version/${id}`, id, name, description, archived, released, ...(release && { releaseDate: release }) })
/** The versions of an issue, in the order of the project. */
export const presentVersions = (state: State, issue: MockIssue, field: Field, api: string) =>
  versionsOf(state, issue.projectId).filter((v) => issue[field].includes(v.id)).map((v) => shortVersion(api, v))

/** Takes the versions out of a request, and leaves their IDs in the input for the form. */
export function chooseVersions(state: State, issue: MockIssue, input: Record<string, unknown>, update: Record<string, unknown>) {
  for (const field of versionFields) {
    const had = issue[field]
    issue[field] = chooseList(field, versionsOf(state, issue.projectId), had, input, update, 'Choose versions of this project that aren’t archived.',
      (v) => !v.archived || had.includes(v.id))
  }
}

/** One entry for each version that an issue lost or got. */
export function versionChanges(state: State, before: MockIssue, issue: MockIssue): MockChange['items'] {
  const all = versionsOf(state, issue.projectId)
  return versionFields.flatMap((field) => [
    ...all.filter((v) => before[field].includes(v.id) && !issue[field].includes(v.id)).map((v) => ({ field, from: v.name, to: '', fromId: v.id })),
    ...all.filter((v) => issue[field].includes(v.id) && !before[field].includes(v.id)).map((v) => ({ field, from: '', to: v.name, toId: v.id })),
  ])
}

const isDay = (text: string) => /^\d{4}-\d\d-\d\d$/.test(text) && Number.isFinite(Date.parse(text)) && new Date(text).toISOString().startsWith(text)

function read(state: State, project: MockProject, body: Schemas['Version'], old?: MockVersion): Omit<MockVersion, 'id'> {
  const errors: Record<string, string> = {}
  const day = (key: 'startDate' | 'releaseDate', before = '') => {
    if (!(key in body)) return before
    const text = body[key] as string | null ?? ''
    if (text && (typeof text !== 'string' || !isDay(text))) errors[key] = 'Use a date such as 2027-01-31.'
    return text
  }
  const name = (body.name ?? old?.name ?? '').trim()
  const description = body.description ?? old?.description ?? ''
  const start = day('startDate', old?.start), release = day('releaseDate', old?.release)
  // eslint-disable-next-line no-control-regex
  if (!name || [...name].length > 255 || /[\x00-\x1f\x7f]/.test(name)) errors.name = 'Use 1 to 255 characters on one line.'
  if (new TextEncoder().encode(description).length > 16384) errors.description = 'Use at most 16,384 bytes.'
  if (!errors.startDate && !errors.releaseDate && start && release && start > release) errors['releaseDate' in body || !('startDate' in body) ? 'releaseDate' : 'startDate'] = 'The release can’t be before the start.'
  if (!errors.name && versionsOf(state, project.id).some((v) => v !== old && same(v.name, name))) errors.name = 'Another version of the project has this name.'
  if (Object.keys(errors).length) throw new ApiError(400, '', errors)
  return { projectId: project.id, name, description, start, release, released: body.released ?? old?.released ?? false, archived: body.archived ?? old?.archived ?? false }
}

export function versionHandlers(record: (state: State, issue: MockIssue, before: MockIssue) => void): Pick<Handlers, Operations> {
  function find(state: State, id: string | null | undefined) {
    const found = visibleVersions(state).find((v) => v.id === id)
    if (!found) throw notFound('The version')
    return found
  }
  function progress(state: State, v: MockVersion, field: Field = 'fixVersions') {
    const found = state.issues.filter((i) => i[field].includes(v.id) && !i.archived && seesIssue(state, i)).map((i) => categoryOf(state, i.statusId).key)
    const count = (key: string) => found.filter((k) => k === key).length
    return { toDo: count('new'), inProgress: count('indeterminate'), done: count('done'), unmapped: 0, total: found.length }
  }
  function full(state: State, api: string, v: MockVersion, query?: URLSearchParams): Schemas['Version'] {
    const { toDo, inProgress, done, unmapped } = progress(state, v)
    return {
      ...shortVersion(api, v), projectId: Number(v.projectId), ...(v.start && { startDate: v.start }),
      overdue: !v.released && !v.archived && !!v.release && v.release < new Date().toISOString().slice(0, 10),
      ...(query?.getAll('expand').flatMap((e) => e.split(',')).includes('issuesstatus') && { issuesStatusForFixVersion: { toDo, inProgress, done, unmapped } }),
    }
  }
  function paged<T>(query: URLSearchParams, all: T[]) {
    const startAt = Number(query.get('startAt') ?? 0), maxResults = Math.min(100, Number(query.get('maxResults') ?? 50))
    const values = all.slice(startAt, startAt + maxResults)
    return { startAt, maxResults, total: all.length, isLast: startAt + values.length >= all.length, values }
  }
  /** Another version that issues can get in place of v. */
  const replacement = (state: State, v: MockVersion, id: string) => versionsOf(state, v.projectId).find((o) => o.id === id && o !== v && !o.archived)
  function replace(state: State, old: MockVersion, next: Partial<Record<Field, MockVersion>>, fields: readonly Field[], which = (_: MockIssue) => true) {
    for (const issue of state.issues.filter((i) => fields.some((f) => i[f].includes(old.id)) && which(i))) {
      const before = { ...issue }
      for (const field of fields.filter((f) => issue[f].includes(old.id))) {
        issue[field] = [...new Set([...issue[field].filter((id) => id !== old.id), ...(next[field] ? [next[field].id] : [])])]
      }
      if (seesIssue(state, issue)) issue.updated = new Date().toISOString()
      record(state, issue, before)
    }
  }
  function drop(state: State, old: MockVersion, next: Partial<Record<Field, MockVersion>>) {
    replace(state, old, next, versionFields)
    state.versions = state.versions.filter((v) => v !== old)
  }
  const another = 'Choose another version of the project that isn’t archived.'
  const orders: Record<string, (v: MockVersion) => string> = {
    name: (v) => v.name.toLowerCase(), description: (v) => v.description.toLowerCase(), startDate: (v) => v.start, releaseDate: (v) => v.release,
  }
  const statusOf = (v: MockVersion) => v.archived ? 'archived' : v.released ? 'released' : 'unreleased'
  return {
    createVersion: ({ state, view, body }) => {
      if (body.project === undefined && body.projectId === undefined) throw new ApiError(400, '', { projectId: 'Name the project.' })
      const project = findProject(state, body.projectId ?? body.project)
      requireAccess(state, project.id)
      const created = { ...read(state, project, body), id: String(state.nextId++) }
      state.versions.push(created)
      return full(state, view.api, created)
    },
    getVersion: ({ state, view, params, query }) => full(state, view.api, find(state, params.id), query),
    updateVersion: ({ state, view, params, body }) => {
      const found = find(state, params.id)
      requireAccess(state, found.projectId)
      const project = findProject(state, found.projectId)
      if ((body.project !== undefined && body.project !== project.key) || (body.projectId !== undefined && String(body.projectId) !== project.id)) throw new ApiError(400, '', { projectId: 'A version can’t change its project.' })
      const changed = read(state, project, body, found)
      const to = body.moveUnfixedIssuesTo
      if (to && !(found.released && changed.released)) {
        const next = replacement(state, found, /\/rest\/api\/3\/version\/(\d+)$/.exec(to)?.[1] ?? '')
        if (!changed.released || !next || next.released) throw new ApiError(400, '', { moveUnfixedIssuesTo: 'Choose another version of the project that isn’t released or archived.' })
        replace(state, found, { fixVersions: next }, ['fixVersions'], (i) => categoryOf(state, i.statusId).key !== 'done')
      }
      return full(state, view.api, Object.assign(found, changed))
    },
    moveVersion: ({ state, view, params, body }) => {
      const found = find(state, params.id)
      requireAccess(state, found.projectId)
      if (!body.after === !body.position || (body.position && !['Earlier', 'Later', 'First', 'Last'].includes(body.position))) throw new ApiError(400, 'Send either after or position.')
      const mine = versionsOf(state, found.projectId)
      const from = mine.indexOf(found)
      mine.splice(from, 1)
      let to = { Earlier: Math.max(from - 1, 0), Later: Math.min(from + 1, mine.length), First: 0, Last: mine.length }[body.position ?? 'First']
      if (body.after) to = mine.findIndex((v) => body.after!.endsWith('/version/' + v.id)) + 1
      if (body.after && !to) throw notFound('The version')
      mine.splice(to, 0, found)
      state.versions = [...state.versions.filter((v) => v.projectId !== found.projectId), ...mine]
      return full(state, view.api, found)
    },
    mergeVersions: ({ state, params }) => {
      const found = find(state, params.id)
      requireAccess(state, found.projectId)
      find(state, params.moveIssuesTo)
      const next = replacement(state, found, params.moveIssuesTo!)
      if (!next) throw new ApiError(400, another)
      drop(state, found, { versions: next, fixVersions: next })
      return undefined
    },
    deleteAndReplaceVersion: ({ state, params, body }) => {
      const found = find(state, params.id)
      requireAccess(state, found.projectId)
      const next: Partial<Record<Field, MockVersion>> = {}
      for (const [key, field] of [['moveAffectedIssuesTo', 'versions'], ['moveFixIssuesTo', 'fixVersions']] as const) {
        if (body[key] == null) continue
        next[field] = replacement(state, found, String(body[key]))
        if (!next[field]) throw new ApiError(400, '', { [key]: another })
      }
      drop(state, found, next)
      return undefined
    },
    getVersionRelatedIssues: ({ state, view, params }) => {
      const found = find(state, params.id)
      return { self: shortVersion(view.api, found).self, issuesFixedCount: progress(state, found).total, issuesAffectedCount: progress(state, found, 'versions').total, issueCountWithCustomFieldsShowingVersion: 0, customFieldUsage: [] }
    },
    getVersionUnresolvedIssues: ({ state, view, params }) => {
      const found = find(state, params.id), { total, done } = progress(state, found)
      return { self: shortVersion(view.api, found).self, issuesCount: total, issuesUnresolvedCount: total - done }
    },
    getProjectVersions: ({ state, view, params, query }) => versionsOf(state, findProject(state, params.projectIdOrKey).id).map((v) => full(state, view.api, v, query)),
    getProjectVersionsPaginated: ({ state, view, params, query }) => {
      const { id } = findProject(state, params.projectIdOrKey)
      const wanted = (query.get('status') ?? '').split(',').filter(Boolean)
      if (wanted.some((s) => !['released', 'unreleased', 'archived'].includes(s))) throw new ApiError(400, 'status can be released, unreleased and archived.')
      const text = (query.get('query') ?? '').toLowerCase()
      const found = versionsOf(state, id).filter((v) => (!wanted.length || wanted.includes(statusOf(v))) && [v.name, v.description].some((s) => s.toLowerCase().includes(text)))
      const order = query.get('orderBy') ?? '', field = order.replace(/^[-+ ]/, ''), down = order.startsWith('-')
      if (field && field !== 'sequence') {
        const key = orders[field]
        if (!key) throw new ApiError(400, 'orderBy names an unknown field.')
        const dates = field.endsWith('Date')
        found.sort((a, b) => {
          const [x, y] = [key(a), key(b)]
          return dates && (!x || !y) ? Number(!x) - Number(!y) : (down ? -1 : 1) * x.localeCompare(y)
        })
      } else if (down) found.reverse()
      return paged(query, found.map((v) => full(state, view.api, v, query)))
    },
    getAllVersions: ({ state, view, params, query }) => {
      const board = state.boards.find((b) => String(b.id) === String(params.boardId) && canWatch(state, b.projectId, state.me))
      if (!board) throw notFound('The board')
      const released = query.get('released') ?? ''
      if (!['', 'true', 'false'].includes(released)) throw new ApiError(400, 'released must be true or false.')
      return paged(query, versionsOf(state, board.projectId).filter((v) => !released || String(v.released) === released).map((v) => full(state, view.api, v)))
    },
  }
}
