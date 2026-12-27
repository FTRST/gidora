import { api, type Schemas } from '../api/client'
import type { Choice, Search } from './search'

function option({ accountId, displayName = '', emailAddress }: Schemas['User']): Choice {
  return { value: accountId!, label: emailAddress ? `${displayName} (\u2068${emailAddress}\u2069)` : displayName, name: displayName }
}

export function people(except: readonly string[] = []): Search {
  return async (query, signal) => {
    const options: Choice[] = []
    for (let startAt = 0; ; startAt += 50) {
      const { data } = await api.GET('/rest/api/3/user/search', { signal, params: { query: { query, startAt, maxResults: 50 } } })
      if (!data) throw new Error()
      for (const u of data) {
        if (!u.accountId || except.includes(u.accountId)) continue
        options.push(option(u))
      }
      if (options.length > 20 || data.length < 50) return { options: options.slice(0, 20), more: options.length > 20 }
    }
  }
}

/** For administrators: who changed something, also people who have left. The log
 * itself knows former names, but only finds them whole. */
export const actors: Search = async (query, signal) => {
  const [everyone, log] = await Promise.all([
    api.GET('/rest/gidora/1/people', { signal, params: { query: { query, maxResults: 21 } } }),
    query ? api.GET('/rest/api/3/auditing/record', { signal, params: { query: { actor: query, limit: 100 } } }) : undefined,
  ])
  if (!everyone.data || (log && !log.data)) throw new Error()
  const found = new Map(everyone.data.slice(0, 20).map(({ user }) => [user.accountId!, option(user)]))
  for (const { authorKey, description: name } of log?.data?.records ?? []) {
    const value = authorKey || name
    if (value && !found.has(value)) found.set(value, { value, label: name || value, name })
  }
  return { options: [...found.values()], more: everyone.data.length > 20 }
}

export function groups(excludeId: string[] = []): Search {
  return async (query, signal) => {
    const { data } = await api.GET('/rest/api/3/groups/picker', { signal, params: { query: { query, caseInsensitive: true, excludeId } } })
    if (!data?.groups) throw new Error()
    return { options: data.groups.map(g => ({ value: g.groupId!, label: g.name! })), more: (data.total ?? 0) > data.groups.length }
  }
}

export const projects: Search = async (query, signal) => {
  const { data } = await api.GET('/rest/api/3/project/search', { signal, params: { query: { query, maxResults: 20, orderBy: 'name' } } })
  if (!data?.values) throw new Error()
  return { options: data.values.map(p => ({ value: p.id!, label: `${p.name} (${p.key})` })), more: !data.isLast }
}

export const filters: Search = async (filterName, signal) => {
  const { data } = await api.GET('/rest/api/3/filter/search', { signal, params: { query: { filterName, isSubstringMatch: true, maxResults: 20 } } })
  if (!data?.values) throw new Error()
  return { options: data.values.map(f => ({ value: f.id!, label: f.name! })), more: !data.isLast }
}

export function issues(currentJQL?: string, currentIssueKey?: string): Search {
  return async (query, signal) => {
    const { data } = await api.GET('/rest/api/3/issue/picker', { signal, params: { query: { query, currentJQL, currentIssueKey } } })
    if (!data?.sections) throw new Error()
    const options = data.sections.flatMap(s => (s.issues ?? []).map(i => ({ value: i.key!, label: `${i.key} ${i.summaryText}` })))
    return { options, more: options.length === 20 }
  }
}
