import { defineStore } from 'pinia'
import { ref } from 'vue'
import { api, type Schemas } from '../api/client'

const PATH = '/rest/gidora/1/session'

// Failed provider sign-ins return with just the error code.
const returnKey = 'gidora.oidcReturn'
export function rememberOidcReturn(path: string) {
  try {
    sessionStorage.setItem(returnKey, path)
  } catch {
    // A successful sign-in still returns to the requested page.
  }
}

export function takeOidcReturn() {
  try {
    const path = sessionStorage.getItem(returnKey)
    sessionStorage.removeItem(returnKey)
    return path
  } catch {
    return null // storage can be blocked
  }
}

/** Who is signed in. The router loads it before the first page. */
export const useSessionStore = defineStore('session', () => {
  const status = ref<'unknown' | 'signedOut' | 'signedIn' | 'failed'>('unknown')
  const user = ref<Schemas['User']>()
  /** Only decides what to show. The server checks every request itself. */
  const administrator = ref(false)

  function set(session: Schemas['Session']) {
    status.value = session.signedIn ? 'signedIn' : 'signedOut'
    if (session.signedIn) takeOidcReturn()
    user.value = session.user
    administrator.value = session.administrator
  }

  // The session can end while a page is open. Any refused request shows that.
  api.use({
    onResponse({ response, schemaPath }) {
      if (response.status === 401 && schemaPath !== PATH) set({ signedIn: false, administrator: false })
    },
  })

  async function load() {
    try {
      const { data } = await api.GET(PATH)
      if (data) set(data)
      else status.value = 'failed'
    } catch {
      status.value = 'failed'
    }
  }

  async function signIn(email: string, password: string): Promise<'done' | 'wrong' | 'failed'> {
    try {
      const { data, response } = await api.POST(PATH, { body: { email, password } })
      if (data) set(data)
      return data ? 'done' : response.status === 401 ? 'wrong' : 'failed'
    } catch {
      return 'failed'
    }
  }

  /** Says whether it worked, so nobody walks away from an open session. */
  async function signOut(): Promise<boolean> {
    try {
      const { response } = await api.DELETE(PATH)
      if (response.ok) set({ signedIn: false, administrator: false })
      return response.ok
    } catch {
      return false
    }
  }

  return { status, user, administrator, load, signIn, signOut }
})
