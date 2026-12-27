<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import PrioritySchemes from './PrioritySchemes.vue'

const { t } = useI18n()
const data = ref<Schemas['PriorityCatalogue']>()
const failed = ref(false)

async function load() {
  failed.value = false
  try {
    const { data: found, response } = await api.GET('/rest/gidora/1/priorities')
    if (!found) throw response
    data.value = found
  } catch {
    failed.value = true
  }
}
void load()
</script>

<template>
  <PageHeader :title="t('priorities.schemes')" />
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!data" />
  <div v-else class="max-w-3xl wrap-anywhere">
    <PrioritySchemes :priorities="data.priorities" :schemes="data.schemes" :load="load" />
  </div>
</template>
