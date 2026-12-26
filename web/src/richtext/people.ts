import { defineStore } from 'pinia'
import { reactive, watch } from 'vue'
import { api, type Schemas } from '../api/client'
import { useSessionStore } from '../stores/session'

/** Where a text is, which decides whom it can mention. */
export type Place = { issueKey: string } | { projectKey: string }
export type Person = { id: string; name: string }

const most = 50

/** The current names of mentioned people. */
export const usePeople = defineStore('mentionedPeople', () => {
  const session = useSessionStore()
  const names = reactive(new Map<string, string>())
  const asked = new Set<string>()
  let waiting: string[] = []

  async function load() {
    const ids = waiting
    waiting = []
    for (let i = 0; i < ids.length; i += most) {
      const some = ids.slice(i, i + most)
      try {
        const { data } = await api.GET('/rest/api/3/user/bulk', { params: { query: { accountId: some, maxResults: most } } })
        for (const user of data?.values ?? []) remember({ id: user.accountId!, name: user.displayName! })
      } catch {
        // The saved name stays. Another text may ask again.
        for (const id of some) asked.delete(id)
      }
    }
  }
  function remember({ id, name }: Person) {
    asked.add(id)
    names.set(id, name)
  }

  /** A person's name. Undefined at first, and for people that the reader can't see. */
  function nameOf(id: unknown): string | undefined {
    if (typeof id !== 'string' || !id) return
    if (!asked.has(id)) {
      asked.add(id)
      if (waiting.push(id) === 1) queueMicrotask(load)
    }
    return names.get(id)
  }
  // Someone else may see other people.
  watch(() => session.user?.accountId, () => {
    names.clear()
    asked.clear()
  })
  return { nameOf, remember }
})

/** People who can see the text, by a part of their name. */
export async function findPeople(place: Place, query: string, signal: AbortSignal): Promise<Person[]> {
  const { data } = await api.GET('/rest/api/3/user/viewissue/search', { params: { query: { ...place, query, maxResults: 8 } }, signal })
  return (data ?? []).map((user: Schemas['User']) => ({ id: user.accountId!, name: user.displayName! }))
}
