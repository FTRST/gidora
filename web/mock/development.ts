import type { Schemas } from '../src/api/client'
import { webHost } from '../src/issues/webLinks.ts'
import type { Reply, RequestBody } from './contract.ts'
import { isFound, type MockIssue, type State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'

type Repo = RequestBody<'storeDevelopmentInformation'>['repositories'][number]
type Build = RequestBody<'submitBuilds'>['builds'][number]
type Deployment = RequestBody<'submitDeployments'>['deployments'][number]
type Group = 'commits' | 'branches' | 'pullRequests'
type Child = NonNullable<Repo[Group]>[number]
type Run = Build | Deployment
type Params = Record<string, string>
type Entry = {
  kind: Group | 'repositories' | 'builds' | 'deployments'
  repository: string
  version: number
  properties?: Params
  data: Repo | Child | Run
  issues: string[]
  item?: Schemas['DevelopmentItem']
}
const entries = new WeakMap<State, Map<string, Entry>>()
function all(state: State) {
  if (!entries.has(state)) entries.set(state, new Map())
  return entries.get(state)!
}
const groups: Group[] = ['commits', 'branches', 'pullRequests']
const key = (...parts: (string | number)[]) => JSON.stringify(parts)
const buildKey = (p: Params) => key('builds', p.pipelineId!, Number(p.buildNumber))
const deployKey = (p: Params) => key('deployments', p.pipelineId!, p.environmentId!, Number(p.deploymentSequenceNumber))
function get(state: State, id: string) {
  const entry = all(state).get(id)
  if (!entry) throw notFound('Development information')
  return entry
}
function store(state: State, id: string, entry: Entry) {
  if (!webHost(entry.data.url) || !Number.isSafeInteger(entry.version) || entry.version < 0) throw new ApiError(400)
  if ((all(state).get(id)?.version ?? -1) < entry.version) all(state).set(id, entry)
}
function limit(query: URLSearchParams) {
  const n = Number(query.get('_updateSequenceId') ?? query.get('_updateSequenceNumber') ?? Number.MAX_SAFE_INTEGER)
  if (!Number.isSafeInteger(n) || n < 0) throw new ApiError(400)
  return n
}
function matching(state: State, kind: Entry['kind'], query: URLSearchParams) {
  const props = [...query].filter(([name]) => !name.startsWith('_'))
  if (!props.length) throw new ApiError(400)
  return [...all(state)].filter(([, e]) => e.kind === kind && e.version <= limit(query) && props.every(([k, v]) => e.properties?.[k] === v))
}
function remove(state: State, id: string, query: URLSearchParams): undefined {
  if ((all(state).get(id)?.version ?? Infinity) <= limit(query)) all(state).delete(id)
}
function removeRepo(state: State, repo: string, query: URLSearchParams): undefined {
  for (const [id, e] of all(state)) if (e.repository === repo && e.kind !== 'repositories') remove(state, id, query)
  if (![...all(state).values()].some(e => e.repository === repo && e.kind !== 'repositories')) remove(state, key(repo), query)
}
const recent = (a: Entry, b: Entry) => Date.parse(b.item!.updated) - Date.parse(a.item!.updated)

export function developmentHandlers(find: (s: State, key: string) => MockIssue | undefined) {
  function issues(state: State, data: Child | Run) {
    const keys = [...(data.issueKeys ?? [])]
    for (const a of data.associations ?? []) {
      if (a.associationType === 'issueKeys' || a.associationType === 'issueIdOrKeys') keys.push(...a.values)
    }
    if (keys.length > 500) throw new ApiError(400)
    return keys.flatMap(k => {
      const i = find(state, k)
      return i && isFound(state, i) ? [i.id] : []
    })
  }
  function saveRun(state: State, data: Run, properties?: Params) {
    const build = 'buildNumber' in data
    const id = build ? key('builds', data.pipelineId, data.buildNumber) : key('deployments', data.pipeline.id, data.environment.id, data.deploymentSequenceNumber)
    store(state, id, { kind: build ? 'builds' : 'deployments', repository: '', data, properties, issues: issues(state, data), version: data.updateSequenceNumber,
      item: { title: data.displayName, state: data.state, updated: data.lastUpdated, author: '', url: data.url, detail: build ? data.pipelineId : data.environment.displayName } })
  }
  return {
    storeDevelopmentInformation({ state, body }) {
      const accepted: NonNullable<Reply<'storeDevelopmentInformation'>['acceptedDevinfoEntities']> = {}
      for (const raw of body.repositories) {
        const repo: Repo = JSON.parse(JSON.stringify(raw, (k, v) => ['avatar', 'email'].includes(k) ? undefined : v))
        const { id } = repo
        const ids: Partial<Record<Group, string[]>> = {}
        for (const kind of groups) {
          ids[kind] = (repo[kind] ?? []).map(data => {
            const item = 'lastCommit' in data ? { title: data.name, author: data.lastCommit.author.name ?? '', state: '', detail: '', updated: data.lastCommit.authorTimestamp }
              : 'title' in data ? { title: data.title, author: data.author.name ?? '', state: data.status, detail: data.sourceBranch, updated: data.lastUpdate }
              : { title: data.message, author: data.author.name ?? '', state: '', detail: data.displayId, updated: data.authorTimestamp }
            store(state, key(id, kind, data.id), { kind, repository: id, data, properties: body.properties, version: data.updateSequenceId, issues: issues(state, data), item: { ...item, url: data.url } })
            return data.id
          })
          delete repo[kind]
        }
        store(state, key(id), { kind: 'repositories', repository: id, data: repo, version: repo.updateSequenceId, issues: [], properties: body.properties })
        accepted[id] = ids
      }
      return { acceptedDevinfoEntities: accepted, failedDevinfoEntities: {}, unknownIssueKeys: [], unknownAssociations: [] }
    },
    getRepository({ state, params }) {
      const id = params.repositoryId!
      const children = [...all(state).values()].filter(e => e.item && e.repository === id).sort(recent).slice(0, 400)
      return { ...get(state, key(id)).data, ...Object.fromEntries(groups.map(k => [k, children.filter(e => e.kind === k).map(e => e.data)])) } as Repo
    },
    existsByProperties: ({ state, query }) => ({ hasDataMatchingProperties: matching(state, 'repositories', query).length > 0 }),
    deleteRepository: ({ state, params, query }) => removeRepo(state, params.repositoryId!, query),
    deleteByProperties({ state, query }) {
      for (const [, e] of matching(state, 'repositories', query)) removeRepo(state, e.repository, query)
    },
    deleteEntity({ state, params, query }) {
      const kind = { commit: 'commits', branch: 'branches', pull_request: 'pullRequests' }[params.entityType!]
      if (!kind) throw new ApiError(400)
      remove(state, key(params.repositoryId!, kind, params.entityId!), query)
    },
    submitBuilds({ state, body }) {
      const acceptedBuilds = body.builds.map(b => {
        saveRun(state, b, body.properties)
        return { pipelineId: b.pipelineId, buildNumber: b.buildNumber }
      })
      return { acceptedBuilds, rejectedBuilds: [], unknownIssueKeys: [], unknownAssociations: [] }
    },
    submitDeployments({ state, body }) {
      const acceptedDeployments = body.deployments.map(d => {
        saveRun(state, d, body.properties)
        return { pipelineId: d.pipeline.id, environmentId: d.environment.id, deploymentSequenceNumber: d.deploymentSequenceNumber }
      })
      return { acceptedDeployments, rejectedDeployments: [], unknownIssueKeys: [], unknownAssociations: [] }
    },
    getBuildByKey({ state, params }) {
      const build = get(state, buildKey(params)).data as Build
      const testInfo = build.testInfo && { numberSkipped: 0, ...build.testInfo }
      return { ...build, schemaVersion: '1.0', testInfo }
    },
    getDeploymentByKey: ({ state, params }) => ({ ...get(state, deployKey(params)).data as Deployment, schemaVersion: '1.0' }),
    getDeploymentGatingStatusByKey({ state, params }) {
      const d = get(state, deployKey(params)).data as Deployment
      return { pipelineId: d.pipeline.id, environmentId: d.environment.id, deploymentSequenceNumber: d.deploymentSequenceNumber, gatingStatus: 'allowed', details: [] }
    },
    deleteBuildByKey: ({ state, params, query }) => remove(state, buildKey(params), query),
    deleteDeploymentByKey: ({ state, params, query }) => remove(state, deployKey(params), query),
    deleteBuildsByProperty({ state, query }) {
      for (const [id] of matching(state, 'builds', query)) all(state).delete(id)
    },
    deleteDeploymentsByProperty({ state, query }) {
      for (const [id] of matching(state, 'deployments', query)) all(state).delete(id)
    },
    getIssueDevelopment({ state, params, query }) {
      const issue = find(state, params.issueIdOrKey!)
      if (!issue) throw notFound('Issue')
      const entries = [...all(state).values()].filter(e => e.issues.includes(issue.id)).sort(recent)
      const group = (k: Entry['kind']) => entries.filter(e => e.kind === k)
      const commits = group('commits')
      const start = Number(query.get('startAt') ?? 0)
      const size = Math.min(10, Number(query.get('maxResults') ?? 10))
      const items = (list: Entry[]) => list.slice(0, 10).map(e => e.item!)
      const builds = new Map<string, Entry>()
      for (const e of group('builds')) {
        const b = e.data as Build
        const older = builds.get(b.pipelineId)?.data as Build | undefined
        if (!older || older.buildNumber < b.buildNumber) builds.set(b.pipelineId, e)
      }
      const deployments = new Map<string, Entry>()
      for (const e of group('deployments').reverse()) deployments.set((e.data as Deployment).environment.id, e)
      return {
        pullRequests: items(group('pullRequests').sort((a, b) => Number(b.item!.state === 'OPEN') - Number(a.item!.state === 'OPEN'))),
        branches: items(group('branches')), commits: items(commits.slice(start, start + size)), totalCommits: commits.length,
        builds: items([...builds.values()].sort(recent)), deployments: items([...deployments.values()].sort(recent)),
      }
    },
  } satisfies Partial<Handlers>
}
