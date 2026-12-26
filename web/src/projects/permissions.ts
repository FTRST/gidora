import { computed, ref, shallowRef, watch } from 'vue'
import { api, type Schemas } from '../api/client'

export function usePermissions(context: 'projectId' | 'projectKey' | 'issueKey' | 'permissions', value: () => string | undefined) {
  const permissions = shallowRef<Schemas['Permissions']['permissions']>()
  const failed = ref(false)
  const missing = ref(false)
  let latest = 0

  async function loadPermissions() {
    const id = value()
    const request = ++latest
    failed.value = missing.value = false
    if (!id) return
    try {
      const { data, response } = await api.GET('/rest/api/3/mypermissions', { params: { query: { [context]: id } } })
      if (request !== latest) return
      missing.value = response.status === 404
      permissions.value = data?.permissions
      failed.value = !permissions.value
    } catch {
      if (request !== latest) return
      permissions.value = undefined
      failed.value = true
    }
  }

  watch(value, () => {
    permissions.value = undefined
    void loadPermissions()
  }, { immediate: true })
  const can = (key: string) => permissions.value?.[key]?.havePermission === true
  const pending = computed(() => !!value() && !permissions.value && !failed.value)
  return { can, failed, missing, pending, loadPermissions }
}
