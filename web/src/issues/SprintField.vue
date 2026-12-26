<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import InlineEdit from '../ui/InlineEdit.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import type { Fields } from './useIssue'
import { useSprints } from './useSprints'

const props = defineProps<{ issue: string; fields: Fields; allowed: boolean; inBacklog: boolean; refresh: () => Promise<void> }>()
const { t } = useI18n()
const { board, options, loading, failed, load } = useSprints(() => props.allowed ? props.fields.project?.id : undefined)
const editable = computed(() => options.value.length > 1)
const current = computed(() => String(props.fields.sprint?.id ?? ''))
const draft = ref('')
const unavailable = ref(false)

async function save() {
  if (draft.value === current.value) return
  const body = { issues: [props.issue] }
  try {
    const { response } = draft.value
      ? await api.POST('/rest/agile/1.0/sprint/{sprintId}/issue', { params: { path: { sprintId: Number(draft.value) } }, body })
      : await api.POST('/rest/agile/1.0/backlog/{boardId}/issue', { params: { path: { boardId: board.value } }, body })
    if (response.status === 204) {
      await props.refresh()
      return
    }
    if (response.status === 400 || response.status === 404) {
      await Promise.all([load(), props.refresh()])
      draft.value = current.value
      unavailable.value = !editable.value
      return t('sprint.unavailable')
    }
  } catch {
    return t('issue.saveFailed')
  }
  return t('issue.saveFailed')
}
</script>

<template>
  <InlineEdit v-if="editable || fields.sprint || fields.closedSprints?.length" :key="String(editable)"
    :label="t('sprint.title')" :save="editable ? save : undefined" @start="draft = current">
    <span v-if="fields.sprint" class="block wrap-anywhere"><bdi>{{ fields.sprint.name }}</bdi></span>
    <span v-else-if="editable" class="block wrap-anywhere">{{ t(inBacklog ? 'nav.backlog' : 'issue.none') }}</span>
    <span v-for="s in fields.closedSprints" :key="s.id" class="block wrap-anywhere text-muted"><bdi>{{ s.name }}</bdi> · {{ t('sprint.closed') }}</span>
    <template #editor><SelectInput v-model="draft" :options="options" /></template>
  </InlineEdit>
  <p v-if="unavailable && !editable" role="alert" class="text-accent">{{ t('sprint.unavailable') }}</p>
  <LoadingSpinner v-if="loading" />
  <EmptyState v-else-if="failed" :title="t('issue.choicesFailed')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
</template>
