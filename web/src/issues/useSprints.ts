import { computed, onScopeDispose, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { openSprints, type Sprint } from '../boards/sprints'

/** Pass a project ID only while the person may schedule issues there. */
export function useSprints(project: () => string | undefined) {
  const { t } = useI18n()
  const board = ref(0)
  const sprints = ref<Sprint[]>([])
  const loading = ref(false)
  const failed = ref(false)
  const options = computed(() => [
    { value: '', label: t('nav.backlog') },
    ...sprints.value.map(s => ({ value: String(s.id), label: s.name })),
  ])
  let request: AbortController | undefined
  onScopeDispose(() => request?.abort())

  async function load() {
    request?.abort()
    const projectKeyOrId = project()
    failed.value = false
    loading.value = !!projectKeyOrId
    if (!projectKeyOrId) return
    request = new AbortController()
    const { signal } = request
    try {
      const { data } = await api.GET('/rest/agile/1.0/board', { signal, params: { query: { projectKeyOrId } } })
      const current = data?.values?.[0]
      if (!current?.id) throw new Error()
      const list = current.type === 'scrum' ? await openSprints(current.id, signal) : []
      if (signal.aborted) return
      board.value = current.id
      sprints.value = list
    } catch {
      if (!signal.aborted) {
        failed.value = true
        sprints.value = []
      }
    } finally {
      if (!signal.aborted) loading.value = false
    }
  }
  watch(project, () => {
    board.value = 0
    sprints.value = []
    void load()
  }, { immediate: true, flush: 'sync' })
  return { board, options, loading, failed, load }
}
