<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import NotFoundPage from '../pages/NotFoundPage.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import { catalog, type Catalog } from './catalog'
import WorkflowEditor from './WorkflowEditor.vue'
import WorkflowList from './WorkflowList.vue'

const { t } = useI18n()
const route = useRoute()
const session = useSessionStore()
const data = ref<Catalog>()
const failed = ref(false)
const current = computed(() => data.value?.flows.find(f => f.id === route.params.id))
const missing = computed(() => !session.administrator || !!(data.value && route.params.id && !current.value))
let latest = 0
onBeforeUnmount(() => { latest++ })
async function load() {
  const mine = ++latest
  data.value = undefined
  failed.value = false
  if (!session.administrator) return
  try {
    const result = await catalog()
    if (mine !== latest) return
    data.value = result
  } catch {
    if (mine !== latest) return
    failed.value = true
  }
  void catchFocus(() => document.querySelector('main h1'))
}
watch([() => route.params.id, () => session.administrator], load, { immediate: true })
watch([missing, current], () => {
  pageTitle.value = missing.value ? t('notFound.title') : current.value?.name ?? ''
}, { immediate: true })
</script>

<template>
  <NotFoundPage v-if="missing" />
  <template v-else-if="!data">
    <PageHeader :title="t('workflow.title')" />
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else />
  </template>
  <WorkflowEditor v-else-if="current" :flow="current" :choices="data.choices" :roles="data.roles" :screens="data.screens" :count="data.usage.filter(p => p.flow === current?.id).length" @reload="load" />
  <WorkflowList v-else :catalog="data" @reload="load" />
</template>
