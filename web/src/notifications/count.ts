import { defineStore } from 'pinia'
import { onScopeDispose, ref, watch } from 'vue'
import { api } from '../api/client'
import { useSessionStore } from '../stores/session'

export const useNotificationCount = defineStore('notificationCount', () => {
  const session = useSessionStore()
  const count = ref<number>()
  const checked = ref(false)
  const minute = 60_000
  let delay = minute
  let timer: ReturnType<typeof setTimeout> | undefined
  let request: AbortController | undefined
  let again = false

  function stop() {
    clearTimeout(timer)
    checked.value = false
    request?.abort()
    request = undefined
    again = false
  }

  async function refresh() {
    clearTimeout(timer)
    if (document.hidden || session.status !== 'signedIn') return
    if (request) {
      // A write may have finished since this request started.
      again = true
      return
    }
    checked.value = false
    const current = new AbortController()
    request = current
    let result
    try {
      result = (await api.GET('/rest/gidora/1/notifications/count', { signal: current.signal })).data
    } catch {
      // Network failures back off like server failures.
    }
    if (current.signal.aborted) return
    request = undefined
    if (again) {
      again = false
      return void refresh()
    }
    count.value = result?.count
    checked.value = !!result
    delay = result ? minute : Math.min(8 * minute, delay * 2)
    timer = setTimeout(refresh, delay)
  }

  function visibility() {
    if (document.hidden) stop()
    else void refresh()
  }
  watch([() => session.status, () => session.user?.accountId], () => {
    stop()
    count.value = undefined
    delay = minute
    void refresh()
  }, { immediate: true })
  document.addEventListener('visibilitychange', visibility)
  onScopeDispose(() => {
    stop()
    document.removeEventListener('visibilitychange', visibility)
  })
  return { count, checked, refresh }
})
