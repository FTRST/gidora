import { computed, ref, watch } from 'vue'
import { api, type Schemas } from '../api/client'
import { useSessionStore } from '../stores/session'

export function useMembers(project: () => string | undefined, mine = false) {
  const session = useSessionStore()
  const members = ref<Schemas['ProjectMember'][]>()
  const failed = ref(false)
  const missing = ref(false)
  let latest = 0
  async function loadMembers() {
    const projectIdOrKey = project()
    const request = ++latest
    members.value = undefined
    failed.value = missing.value = false
    if (!projectIdOrKey || (mine && session.administrator)) return
    try {
      const { data, response } = await api.GET('/rest/gidora/1/project/{projectIdOrKey}/member', { params: { path: { projectIdOrKey }, query: mine ? { mine } : undefined } })
      if (request !== latest) return
      missing.value = response.status === 404
      members.value = data
      failed.value = !data
    } catch {
      if (request === latest) failed.value = true
    }
  }
  watch(project, loadMembers, { immediate: true })
  const role = computed(() => session.administrator ? 'Administrator' : members.value?.find(m => m.accountId === session.user?.accountId)?.role)
  return { members, failed, missing, role, loadMembers }
}
