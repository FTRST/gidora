import { api } from '../api/client'

export type Board = { id: number; name: string; key: string; project: string; archived?: boolean }

export async function listBoards(signal: AbortSignal, project?: string) {
  const all: Board[] = []
  for (;;) {
    const { data } = await api.GET('/rest/agile/1.0/board', { signal, params: { query: { startAt: all.length, maxResults: 100, ...(project && { projectKeyOrId: project }) } } })
    if (!data?.values) throw new Error()
    for (const b of data.values) {
      const { projectKey: key, projectName: project } = b.location ?? {}
      if (!key || !b.id) throw new Error()
      all.push({ id: b.id, name: b.name ?? '', key, project: project ?? '' })
    }
    if (data.isLast || !data.values.length) return all
  }
}
