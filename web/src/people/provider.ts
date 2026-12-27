import { api } from '../api/client'

/** What the provider that decides about groups is called, or nothing if that isn't
 * known, and if it sends its changes with SCIM. */
export async function groupsProvider() {
  try {
    const { data } = await api.GET('/rest/gidora/1/sign-in-settings')
    return { name: data?.providers.find((p) => p.id === data.groupsProvider)?.name ?? '', scim: data?.groupsSource === 'scim' }
  } catch {
    return { name: '', scim: false }
  }
}
