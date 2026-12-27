import { api, type Schemas } from '../api/client'

const size = 100

/** The person with this email address, if the server shows one. Adding a
 * person doesn't say which account they got, and an invitation is sent to an account. */
export async function personByEmail(address: string): Promise<Schemas['Person'] | undefined> {
  const wanted = address.trim().toLowerCase()
  try {
    for (let startAt = 0; ; startAt += size) {
      const { data = [] } = await api.GET('/rest/gidora/1/people', { params: { query: { query: wanted, startAt, maxResults: size } } })
      const match = data.find((p) => p.user.emailAddress?.toLowerCase() === wanted)
      // Longer addresses contain this one too, so it can be on a later page.
      if (match || data.length < size) return match
    }
  } catch {
    return undefined
  }
}
