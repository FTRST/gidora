import { api, type Schemas } from '../api/client'
import { choicesOf, fields, hasChoices, kind } from '../fields/fields'
import { actionPeople, kindIn, type NamedField } from './actions'
import { graph, moves, type Status } from './graph'
import { names, people } from './rules'

export const assignment = '/rest/gidora/1/project/{projectIdOrKey}/workflow'

export async function readAssignment(projectIdOrKey: string) {
  const { data, response } = await api.GET(assignment, { params: { path: { projectIdOrKey } } })
  if (response.status === 404) return
  if (!data) throw new Error()
  return { id: data.workflowId, name: data.workflowName }
}

export function statusList(values: Schemas['JiraWorkflowStatus'][]): Status[] {
  return values.map(s => ({ id: s.id!, name: s.name!, description: s.description, statusCategory: s.statusCategory! }))
}

export async function definitions() {
  const { data } = await api.POST('/rest/api/3/workflows', { body: {} })
  if (!data?.workflows || !data.statuses) throw new Error()
  const statuses = statusList(data.statuses)
  return data.workflows.map(f => graph(f, statuses))
}

async function statuses() {
  const all: Status[] = []
  for (;;) {
    const { data } = await api.GET('/rest/api/3/statuses/search', { params: { query: { startAt: all.length } } })
    if (!data?.values) throw new Error()
    all.push(...statusList(data.values))
    if (data.isLast || !data.values.length) return all
  }
}

async function projects() {
  const result: { key: string; name: string; flow: string }[] = []
  let startAt = 0
  for (;;) {
    const { data } = await api.GET('/rest/api/3/project/search', { params: { query: { startAt, maxResults: 100 } } })
    if (!data?.values) throw new Error()
    for (let i = 0; i < data.values.length; i += 8) {
      const batch = await Promise.all(data.values.slice(i, i + 8).map(async p => {
        const flow = await readAssignment(p.id!)
        if (flow) return { key: p.key!, name: p.name!, flow: flow.id }
      }))
      for (const p of batch) if (p) result.push(p)
    }
    startAt += data.values.length
    if (data.isLast || !data.values.length) return result
  }
}

async function roles() {
  const { data } = await api.GET('/rest/api/3/role')
  if (!data) throw new Error()
  return data
}

async function groups() {
  const { data } = await api.GET('/rest/gidora/1/group')
  if (!data) throw new Error()
  return data
}

async function priorities() {
  const { data } = await api.GET('/rest/api/3/priority/search', { params: { query: { maxResults: '50' } } })
  if (!data?.values) throw new Error()
  return data.values.map(p => ({ id: p.id ?? '', name: p.name ?? '' }))
}

export async function readDrafts() {
  const { data } = await api.GET('/rest/gidora/1/workflow-drafts')
  if (!data) throw new Error()
  return data
}

export async function catalog() {
  const [flows, choices, usage, allRoles, allGroups, screens, allPriorities, active, trashed, drafts] = await Promise.all([definitions(), statuses(), projects(), roles(), groups(), api.GET('/rest/gidora/1/screens'), priorities(), fields(false), fields(true), readDrafts()])
  if (!screens.data) throw new Error()
  const all = [...flows.flatMap(f => f.moves), ...drafts.flatMap(d => moves(d.transitions))]
  const used = new Set(all.flatMap(m => m.actions ?? []).map(a => a.parameters.field))
  const allFields: NamedField[] = await Promise.all([...active, ...trashed].map(async (f, n) => ({
    key: f.id, name: f.name, kind: kind(f), trashed: n >= active.length,
    // The editor reads the others when someone chooses them.
    options: n < active.length && hasChoices(f) && used.has(f.id) ? await choicesOf(f.id) : undefined,
  })))
  const named = all.flatMap(m => names(m.conditions))
    .flatMap(c => c.startsWith('accountIds:') && !c.startsWith('accountIds:allow-') ? [c.slice('accountIds:'.length)] : [])
    .concat(all.flatMap(m => actionPeople(m.actions, key => kindIn({ fields: allFields }, key))))
  return { flows, drafts, choices, usage, screens: screens.data.screens, named: { roles: allRoles, groups: allGroups, fields: allFields, priorities: allPriorities, people: await people([...new Set(named)]) } }
}

export type Catalog = Awaited<ReturnType<typeof catalog>>
