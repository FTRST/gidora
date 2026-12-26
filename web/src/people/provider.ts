import { api } from '../api/client'

/** What the identity provider is called, or nothing if that isn't known. */
export async function providerName() {
  try {
    return (await api.GET('/rest/gidora/1/oidc')).data?.name ?? ''
  } catch {
    return ''
  }
}
