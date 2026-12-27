import { api } from '../api/client'

const refused = (status: number) => (status === 403 ? 'bulk.reason.permission' : 'issue.saveFailed')

/** Archives an issue or brings it back. Returns the message for what went wrong. */
export async function archiveIssue(key: string, away: boolean) {
  const body = { issueIdsOrKeys: [key] }
  const { response } = away ? await api.PUT('/rest/api/3/issue/archive', { body }) : await api.PUT('/rest/api/3/issue/unarchive', { body })
  return response.ok ? '' : refused(response.status)
}

/** The same for a project. */
export async function archiveProject(projectIdOrKey: string, away: boolean) {
  const params = { path: { projectIdOrKey } }
  const { response } = away
    ? await api.POST('/rest/api/3/project/{projectIdOrKey}/archive', { params })
    : await api.POST('/rest/api/3/project/{projectIdOrKey}/restore', { params })
  if (response.ok) return ''
  return response.status === 409 ? 'archive.importing' : refused(response.status)
}

/** What the page of an archived issue knows about that. */
export interface Archived {
  at: string
  by?: { displayName?: string }
  /** The whole project is archived. */
  project: boolean
  withParent: boolean
  canRestore: boolean
}
