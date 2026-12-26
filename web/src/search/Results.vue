<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus } from '../app/focus'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { sorted } from './query'

const props = defineProps<{ jql: string; order?: Schemas['JqlQueryOrderByClause']; sortedBy?: string }>()
const emit = defineEmits<{ apply: [jql: string, column: string] }>()
const { t } = useI18n()
const { formatTime } = useDates()
const name = useNames()
const columns = ['type', 'key', 'summary', 'status', 'priority', 'assignee', 'updated']
const issues = shallowRef<Schemas['IssueBean'][]>([])
const total = ref(0)
const token = ref<string>()
const failed = ref(false)
const loading = ref(true)
const restarted = ref(false)
const root = ref<HTMLElement>()
const controller = new AbortController()
onBeforeUnmount(() => controller.abort())
onMounted(async () => {
  await load()
  // Sorting makes a new table. Stay on the same column's button.
  if (props.sortedBy) void catchFocus(() => root.value?.querySelector<HTMLElement>(`[data-sort=${props.sortedBy}]`))
})

async function load(more = false) {
  const signal = controller.signal
  const jql = props.jql
  const before = more ? issues.value.length : 0
  failed.value = false
  loading.value = true
  if (!more) issues.value = []
  try {
    const fields = ['summary', 'issuetype', 'status', 'priority', 'assignee', 'updated']
    const [page, count] = await Promise.all([
      api.POST('/rest/api/3/search/jql', { signal, body: { jql, fields, nextPageToken: more ? token.value : undefined, maxResults: 50 } }),
      more ? undefined : api.POST('/rest/api/3/search/approximate-count', { signal, body: { jql } }),
    ])
    if (signal.aborted) return
    if (more && page.response.status === 400) {
      restarted.value = true
      return load()
    }
    if (!page.data?.issues || (!more && count?.data?.count == null)) throw new Error()
    total.value = count?.data?.count ?? total.value
    issues.value = issues.value.concat(page.data.issues)
    token.value = page.data.nextPageToken
  } catch {
    failed.value = true
  }
  loading.value = false
  if (more || restarted.value) {
    await nextTick()
    const link = Array.from(root.value?.querySelectorAll<HTMLElement>('[data-result]') ?? []).filter((el) => el.offsetWidth)[before]
    const target = link ?? root.value
    target?.focus()
  }
}
</script>

<template>
  <section ref="root" tabindex="-1" :aria-label="t('search.results')">
    <p v-if="restarted" role="alert">{{ t('search.restart') }}</p>
    <p role="status" class="my-3 font-bold">
      <template v-if="!failed && !loading">{{ t('search.shown', { shown: issues.length, total }) }}</template>
    </p>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')">
      <AppButton @click="load()">{{ t('error.retry') }}</AppButton>
    </EmptyState>
    <template v-else-if="issues.length">
      <table class="hidden w-full table-fixed text-start [overflow-wrap:anywhere] xl:table">
        <thead><tr>
          <th v-for="key in columns" :key="key" scope="col" class="text-start" :class="{ 'w-1/3': key === 'summary' }"
            :aria-sort="order?.fields[0]?.field.name === key ? (order.fields[0].direction === 'desc' ? 'descending' : 'ascending') : undefined">
            <AppButton class="max-w-full px-1" :data-sort="key" @click="emit('apply', sorted(jql, order, key), key)">
              {{ t(key === 'key' ? 'search.key' : 'issue.' + key) }}
              <span v-if="order?.fields[0]?.field.name === key" aria-hidden="true">{{ order.fields[0].direction === 'desc' ? '↓' : '↑' }}</span>
            </AppButton>
          </th>
        </tr></thead>
        <tbody>
          <tr v-for="i in issues" :key="i.id" class="border-b border-hair">
            <td>{{ name('type', i.fields?.issuetype?.name) }}</td>
            <td><RouterLink data-result class="flex min-h-11 items-center font-bold text-accent underline" :to="'/browse/' + i.key"><bdi>{{ i.key }}</bdi></RouterLink></td>
            <td><RouterLink class="flex min-h-11 items-center pe-2 text-accent underline" :to="'/browse/' + i.key"><bdi>{{ i.fields?.summary }}</bdi></RouterLink></td>
            <td><bdi>{{ name('status', i.fields?.status?.name) }}</bdi></td>
            <td>{{ name('priority', i.fields?.priority?.name) }}</td>
            <td><bdi>{{ i.fields?.assignee?.displayName ?? t('issue.nobody') }}</bdi></td>
            <td>{{ i.fields?.updated && formatTime(i.fields.updated) }}</td>
          </tr>
        </tbody>
      </table>
      <ul class="grid gap-3 xl:hidden">
        <li v-for="i in issues" :key="i.id">
          <RouterLink data-result class="grid gap-2 rounded border border-rule p-3 [overflow-wrap:anywhere] hover:bg-accent-soft" :to="'/browse/' + i.key">
            <span class="font-bold text-accent underline"><bdi>{{ i.key }}</bdi> · <bdi>{{ i.fields?.summary }}</bdi></span>
            <span>{{ name('type', i.fields?.issuetype?.name) }} · <bdi>{{ name('status', i.fields?.status?.name) }}</bdi> · {{ name('priority', i.fields?.priority?.name) }}</span>
            <span><bdi>{{ i.fields?.assignee?.displayName ?? t('issue.nobody') }}</bdi> · {{ i.fields?.updated && formatTime(i.fields.updated) }}</span>
          </RouterLink>
        </li>
      </ul>
      <AppButton v-if="token" class="mt-4" :disabled="loading" @click="load(true)">{{ t('search.more') }}</AppButton>
    </template>
    <EmptyState v-else-if="!loading" :title="t('search.none')" :text="t('search.try')" />
    <LoadingSpinner v-if="loading" />
  </section>
</template>
