import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import type { Fields } from './useIssue'
import { useNames } from './names'
import type { Option } from './choices'

export function useTypeStatus(fields: () => Fields | undefined, type: () => string | undefined) {
  const { t } = useI18n()
  const display = useNames()
  const choices = ref<Option[]>([])
  const target = ref('')
  const loading = ref(false)
  const failed = ref(false)
  watch([type, () => fields()?.project?.id, () => fields()?.status?.id], async ([kind, projectIdOrKey, status], _, cleanup) => {
    choices.value = []
    target.value = ''
    failed.value = loading.value = false
    if (!kind || !projectIdOrKey || !status || kind === fields()?.issuetype?.id) return
    let current = true
    cleanup(() => { current = false })
    loading.value = true
    try {
      const { data } = await api.GET('/rest/api/3/project/{projectIdOrKey}/statuses', { params: { path: { projectIdOrKey } } })
      const list = data?.find(x => x.id === kind)?.statuses
      if (!list?.length) throw new Error()
      if (current && !list.some(s => s.id === status)) {
        choices.value = [{ value: '', label: t('workflow.choose') }, ...list.map(s => ({ value: s.id!, label: display('status', s.name!) }))]
      }
    } catch {
      if (current) failed.value = true
    } finally {
      if (current) loading.value = false
    }
  }, { flush: 'sync' })
  const problem = computed(() => loading.value || failed.value ? t('issue.loadChoicesFailed') : choices.value.length && !target.value ? t('workflow.choose') : '')
  return { choices, target, problem }
}
