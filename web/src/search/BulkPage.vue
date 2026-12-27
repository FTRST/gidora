<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'

const { t } = useI18n()
const bulkText = (key: string) => {
  const message = `bulk.${key}`
  return t(message)
}
const route = useRoute()
const id = computed(() => String(route.params.id ?? ''))
const jobs = ref<Schemas['BulkJob'][]>([])
const loading = ref(true)
const failure = ref('')
const stopping = ref(false)
const running = (job: Schemas['BulkJob']) => ['RUNNING', 'ENQUEUED'].includes(job.status)
let timer: ReturnType<typeof setTimeout>
let version = 0

async function load() {
  const current = ++version
  clearTimeout(timer)
  failure.value = ''
  loading.value = true
  try {
    const result = id.value
      ? await api.GET('/rest/api/3/task/{taskId}', { params: { path: { taskId: id.value } } })
      : await api.GET('/rest/gidora/1/bulk')
    if (current !== version) return
    if (result.response.status === 404) { failure.value = 'bulk.notFound'; return }
    if (!result.data) throw new Error()
    jobs.value = Array.isArray(result.data) ? result.data : [result.data.result as Schemas['BulkJob']]
    if (jobs.value.some(running)) timer = setTimeout(load, 1500)
    else void catchFocus(() => document.querySelector<HTMLElement>('main h1'))
  } catch {
    if (current === version) failure.value = 'error.title'
  } finally {
    if (current === version) loading.value = false
  }
}
watch(id, () => { jobs.value = []; void load() }, { immediate: true })
onBeforeUnmount(() => { version++; clearTimeout(timer) })

async function cancel(taskId: string) {
  if (stopping.value) return
  stopping.value = true
  const current = ++version
  clearTimeout(timer)
  try {
    const { response } = await api.POST('/rest/api/3/task/{taskId}/cancel', { params: { path: { taskId } } })
    if (!response.ok) throw new Error()
    if (current === version) await load()
  } catch {
    if (current === version) failure.value = 'issue.saveFailed'
  } finally {
    stopping.value = false
  }
}
</script>

<template>
  <PageHeader :title="t('bulk.title')">
    <RouterLink v-if="id" class="inline-flex min-h-11 items-center text-accent underline" to="/bulk">{{ t('bulk.recent') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center text-accent underline" to="/search">{{ t('nav.search') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="failure" :title="t(failure)">
    <AppButton @click="load">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <LoadingSpinner v-else-if="loading && !jobs.length" />
  <EmptyState v-else-if="!jobs.length" :title="t('bulk.empty')" />
  <section v-for="job in jobs" v-else :key="job.id" class="grid gap-2 border-b border-rule py-4 wrap-anywhere">
    <h2 class="text-lg">
      <RouterLink class="inline-flex min-h-11 items-center text-accent underline" :to="'/bulk/' + job.id">{{ bulkText(job.action) }} · {{ job.id }}</RouterLink>
    </h2>
    <p role="status">{{ bulkText(job.status) }}</p>
    <p>{{ t('bulk.progress', job) }}</p>
    <div v-if="running(job)">
      <AppButton @click="cancel(job.id)">{{ t('bulk.stop') }}</AppButton>
    </div>
    <ul v-if="job.failed && id">
      <li v-for="(item, n) in job.failures" :key="n" class="py-1">
        <bdi v-if="item.key" class="me-2 font-bold">{{ item.key }}</bdi>{{ bulkText(`reason.${item.reason}`) }}
      </li>
    </ul>
  </section>
</template>
