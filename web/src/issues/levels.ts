import { lower } from '../i18n'
import { api, type Schemas } from '../api/client'
import { quote } from '../search/query'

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

type Found = Pick<Schemas['IssueBean'], 'key' | 'fields'>
/** One page of what a query finds. A query that the server refuses finds nothing. */
async function find(jql: string) {
  const { data, response } = await api.POST('/rest/api/3/search/jql', { body: { jql, fields: ['summary'], maxResults: 100 } })
  if (response.status === 400) return { issues: [], whole: true }
  if (!data?.issues) throw new Error()
  return { issues: data.issues as Found[], whole: !data.nextPageToken }
}

/** Issues of these types whose key or summary has the text, the last changed ones first. */
export const findParents = (project: string, types: string[], text: string) => findAmong(`project = ${project} AND type in (${types.join(', ')})`, text)
/** The same for every issue of a project, by its key. */
export const findInProject = (key: string, text: string) => findAmong(`project = ${quote(key)}`, text)

async function findAmong(among: string, text: string) {
  const recent = await find(`${among} ORDER BY updated DESC`)
  const part = text.trim().toLowerCase()
  const query = lower(text.trim())
  const has = ({ key, fields }: Found) => key?.toLowerCase().includes(part) || lower(fields?.summary ?? '').includes(query)
  const found = recent.issues.filter(has)
  if (part && !recent.whole) {
    // The others can only be found by whole words or by their key.
    const words = await find(`${among} AND summary ~ ${quote(part)} ORDER BY updated DESC`)
    const named = /^[a-z][a-z0-9]*-\d+$/.test(part) ? await find(`${among} AND issue = "${part}"`) : { issues: [] }
    found.push(...named.issues, ...words.issues)
  }
  return [...new Map(found.map((i) => [i.key!, `${i.key} ${i.fields?.summary}`])).entries()].map(([value, label]) => ({ value, label }))
}
