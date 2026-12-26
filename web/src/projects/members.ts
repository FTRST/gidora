import { ref, watch } from 'vue'
import { api, type Schemas } from '../api/client'

export function useMembers(project: () => string | undefined) {
  const members = ref<Schemas['ProjectMember'][]>()
  const groups = ref<Schemas['ProjectGroup'][]>([])
  const roles = ref<Schemas['ProjectRole'][]>([])
  const failed = ref(false)
  const missing = ref(false)
  let latest = 0
  let loaded: string | undefined
  async function loadMembers() {
    const projectIdOrKey = project()
    const request = ++latest
    // Loading the same project again keeps the list, and so the focus in it.
    if (projectIdOrKey !== loaded) members.value = undefined
    loaded = projectIdOrKey
    failed.value = missing.value = false
    if (!projectIdOrKey) return
    try {
      const [{ data, response }, list, given] = await Promise.all([
        api.GET('/rest/gidora/1/project/{projectIdOrKey}/member', { params: { path: { projectIdOrKey } } }),
        api.GET('/rest/api/3/role'),
        api.GET('/rest/gidora/1/project/{projectIdOrKey}/group', { params: { path: { projectIdOrKey } } }),
      ])
      if (request !== latest) return
      missing.value = response.status === 404
      roles.value = list.data ?? []
      groups.value = given.data ?? []
      members.value = data
      failed.value = !data || !given.data || !roles.value.length
    } catch {
      if (request !== latest) return
      members.value = undefined
      failed.value = true
    }
  }
  watch(project, loadMembers, { immediate: true })
  return { roles, groups, members, failed, missing, loadMembers }
}
