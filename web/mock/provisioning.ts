import { randomUUID } from 'node:crypto'
import type { State } from './data.ts'
import { ApiError, notFound } from './errors.ts'
import type { Handlers } from './handlers.ts'
import { can } from './permissions.ts'

const day = 86400000
function check(state: State) {
  if (!can(state, 'ADMINISTER')) throw new ApiError(403, 'Only administrators can manage accounts.')
}
const nameOf = (state: State, id: string) => state.providers.find((p) => p.id === id)?.name ?? id

/** What the list of people says about the provider that manages an account. */
export function managerOf(state: State, id: string) {
  const m = state.managed.get(id)
  return m ? { managedBy: { id: m.provider, name: nameOf(state, m.provider) }, deactivatedByProvider: !m.active } : {}
}

export const provisioningHandlers = {
  getProvisioning: ({ state }) => {
    check(state)
    const managers = [...state.managed.values()].map((m) => m.provider)
    const ids = new Set([...state.providers.map((p) => p.id), ...[...state.scimAccess.keys(), ...managers].sort()])
    return [...ids].map((id) => ({
      id, name: nameOf(state, id), available: state.providers.some((p) => p.id === id),
      accounts: managers.filter((m) => m === id).length, ...state.scimAccess.get(id),
    }))
  },
  createProvisioningToken: ({ state, params, body }) => {
    check(state)
    const id = params.providerId!
    if (!state.providers.some((p) => p.id === id)) throw notFound('The sign-in provider')
    const { oldTokenUntil: _, ...before } = state.scimAccess.get(id) ?? {}
    const replaced = state.scimAccess.has(id) && body.keepOld
    state.scimAccess.set(id, { ...before, tokenCreated: new Date().toISOString(), ...(replaced ? { oldTokenUntil: new Date(Date.now() + day).toISOString() } : {}) })
    return { token: `gidora_scim_MOCK${randomUUID()}` }
  },
  removeProvisioning: ({ state, params, query }) => {
    check(state)
    const id = params.providerId!
    let found = state.scimAccess.delete(id)
    if (query.get('release') === 'true') {
      for (const [account, m] of state.managed) if (m.provider === id) found = state.managed.delete(account)
    }
    if (!found) throw new ApiError(404, 'This provider has no access token.')
    return undefined
  },
  releaseAccount: ({ state, params }) => {
    check(state)
    if (!state.managed.delete(params.accountId!)) throw new ApiError(404, 'No provider manages this account.')
    return undefined
  },
} satisfies Partial<Handlers>
