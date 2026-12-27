import { api } from '../api/client'
import { listBoards } from '../boards/boards'
import { emptySprint, type SprintReport } from '../boards/burndown'
import { filterProgress, history, sprintReport, velocity, type FilterProgress, type StatusHistory, type Velocity } from '../boards/progress'
import type { Sprint } from '../boards/sprints'
import { check, Stop } from './problems'
import type { Read } from './queue'
import type { Config } from './settings'

export type Report = { config: Config } & (
  | { kind: 'progress'; data: FilterProgress }
  | { kind: 'history'; project: string; data: StatusHistory }
  | { kind: 'velocity'; project: string; data: Velocity }
  | { kind: 'burndown'; project: string; data: SprintReport }
)

async function resolveSprint({ boardId, sprint }: Config, project: string, signal: AbortSignal, read: Read) {
  if (sprint === 'last') {
    const page = await read(['closed', project], async () => check(await api.GET('/rest/gidora/1/project/{projectIdOrKey}/closed-sprints', {
      signal, params: { path: { projectIdOrKey: project }, query: { maxResults: 1 } },
    }), 'board'))
    if (!page.values.length) throw new Stop('closed')
    return page.values[0]!.sprint.id
  }
  if (sprint !== 'active') return Number(sprint)
  const page = await read(['active', boardId], async () => check(await api.GET('/rest/agile/1.0/board/{boardId}/sprint', {
    signal, params: { path: { boardId: Number(boardId) } }, querySerializer: () => 'state=active',
  }), 'board')) as { values: Sprint[] }
  if (!page.values.length) throw new Stop('active')
  return page.values[0]!.id
}

export async function readReport(module: string, config: Config, signal: AbortSignal, read: Read): Promise<Report> {
  const { boardId, filterId, days, per, status } = config
  if (module === 'gidora:created-finished') {
    if (!filterId) throw new Stop('unset')
    const data = await read(['progress', filterId, days, per], async () => check(await filterProgress(Number(filterId), days, per, signal)))
    if (!data.days.some((d) => d.created || d.finished)) throw new Stop('noChanges')
    return { kind: 'progress', config, data }
  }
  if (!boardId) throw new Stop('unset')
  const boards = await read(['boards'], () => listBoards(signal))
  const project = boards.find((b) => String(b.id) === boardId)?.key
  if (!project) throw new Stop('board')
  if (module === 'gidora:status-history') {
    const data = await read(['history', project, days], async () => check(await history(project, days, signal), 'board'))
    if (!data.statuses.some((s) => !status || s.id === status)) throw new Stop('noIssues')
    return { kind: 'history', config, project, data }
  }
  if (module === 'gidora:velocity') {
    const data = await read(['velocity', project], async () => check(await velocity(project, signal), 'board'))
    if (!data.sprints.length) throw new Stop('closed')
    if (!data.sprints.some((s) => s.planned?.issues || s.finished?.issues)) throw new Stop('noWork')
    return { kind: 'velocity', config, project, data }
  }
  const id = await resolveSprint(config, project, signal, read)
  const data = await read(['sprint', id], async () => check(await sprintReport(id, signal), 'sprint'))
  if (data.projectKey !== project) throw new Stop('sprint')
  if (data.noBurndown) throw new Stop(data.noBurndown)
  if (emptySprint(data)) throw new Stop('emptySprint')
  return { kind: 'burndown', config, project, data }
}
