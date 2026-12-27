<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import NotFoundPage from '../pages/NotFoundPage.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import { catalog, type Catalog } from './catalog'
import Schemes from './Schemes.vue'
import WorkflowEditor from './WorkflowEditor.vue'
import WorkflowList from './WorkflowList.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const data = ref<Catalog>()
const failed = ref(false)
const current = computed(() => data.value?.flows.find(f => f.id === route.params.id))
const draft = computed(() => data.value?.drafts.find(d => d.workflowId === current.value?.id))
/** What was just done, to say so on the page that opens next. */
const notice = ref('')
let next = ''
/** What another address needs that shows the same data. */
let ready: Catalog | undefined
async function go(path: string, message: string) {
  next = message
  await router.push(path)
}
const missing = computed(() => !session.administrator || !!(data.value && route.params.id && !current.value))
let latest = 0
onBeforeUnmount(() => { latest++ })
async function load() {
  const mine = ++latest
  data.value = undefined
  notice.value = next
  next = ''
  const known = ready
  ready = undefined
  failed.value = false
  if (!session.administrator) return
  try {
    const result = known ?? await catalog()
    if (mine !== latest) return
    const { id } = route.params
    // Someone else can have published or discarded it.
    if (route.params.draft && result.flows.some(f => f.id === id) && !result.drafts.some(d => d.workflowId === id)) {
      next = 'draft.gone'
      ready = result
      return void router.replace(`/workflows/${id}`)
    }
    data.value = result
  } catch {
    if (mine !== latest) return
    failed.value = true
  }
  void catchFocus(() => document.querySelector('main h1'))
}
watch([() => route.params.id, () => route.params.draft, () => session.administrator], load, { immediate: true })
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
  <WorkflowEditor v-else-if="current" :flow="current" :draft="draft" :editing="!!route.params.draft && !!draft" :notice="notice" :choices="data.choices" :named="data.named" :screens="data.screens" :count="data.usage.filter(p => p.flow === current?.id).length" @reload="load" @go="go" />
  <template v-else><WorkflowList :catalog="data" @reload="load" /><Schemes @saved="load" /></template>
</template>
