import { api } from '../api/client'

/** The levels of issue types: a sub-task is below a standard issue, which can be in an epic. */
export const levels = { subtask: -1, standard: 0, epic: 1 }
export type TypeAt = { id: string; name: string; level: number }

/** The types that a project offers, with their levels. Undefined if they can't be read. */
export async function typesByLevel(project: string): Promise<TypeAt[] | undefined> {
  try {
    const { data } = await api.GET('/rest/api/3/project/{projectId}/hierarchy', { params: { path: { projectId: Number(project) } } })
    return data?.hierarchy?.flatMap(({ level = 0, issueTypes = [] }) => issueTypes.map(({ id, name = '' }) => ({ id: String(id), name, level })))
  } catch {
    return
  }
}
