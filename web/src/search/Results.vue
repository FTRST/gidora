<script setup lang="ts">
import SecurityTag from '../issues/SecurityTag.vue'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import ColumnValue from './ColumnValue.vue'
import { isFixed, type Column } from './columns'
import { sorted } from './query'

const props = defineProps<{ jql: string; columns: Column[]; tree: Schemas['JqlQuery']; sortedBy?: string }>()
const emit = defineEmits<{ apply: [jql: string, column: string] }>()
const { t } = useI18n()
const order = props.tree.orderBy
// More columns would break words. Cards have room for them.
const widest = 8
const details = computed(() => props.columns.filter((c) => !isFixed(c.id)))
// The level stands beside the summary, unless it has a column.
const tagged = computed(() => !props.columns.some((c) => c.id === 'security'))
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
  if (props.sortedBy) void catchFocus(() => root.value?.querySelector<HTMLElement>(`[data-sort="${props.sortedBy}"]`))
})

async function load(more = false) {
  const signal = controller.signal
  const jql = props.jql
  const before = more ? issues.value.length : 0
  failed.value = false
  loading.value = true
  if (!more) issues.value = []
  try {
    const fields = ['summary', 'security', ...details.value.map((c) => c.id)]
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
      <table v-if="columns.length <= widest" class="hidden w-full table-fixed text-start [overflow-wrap:anywhere] xl:table">
        <thead><tr>
          <th v-for="{ id, label, sort } in columns" :key="id" scope="col" class="pe-1 text-start" :class="id === 'summary' && (columns.length > 7 ? 'w-1/5' : 'w-1/3')"
            :aria-sort="sort && order?.fields[0]?.field.name === sort ? (order.fields[0].direction === 'desc' ? 'descending' : 'ascending') : undefined">
            <AppButton v-if="sort" class="max-w-full px-1!" :data-sort="sort" @click="emit('apply', sorted(jql, order, sort), sort)">
              <bdi class="min-w-0">{{ label }}</bdi>
              <span v-if="order?.fields[0]?.field.name === sort" aria-hidden="true">{{ order.fields[0].direction === 'desc' ? '↓' : '↑' }}</span>
            </AppButton>
            <bdi v-else>{{ label }}</bdi>
          </th>
        </tr></thead>
        <tbody>
          <tr v-for="i in issues" :key="i.id" class="border-b border-hair">
            <td v-for="c in columns" :key="c.id" class="pe-1">
              <RouterLink v-if="c.id === 'issuekey'" data-result class="flex min-h-11 items-center font-bold text-accent underline" :to="'/browse/' + i.key"><bdi>{{ i.key }}</bdi></RouterLink>
              <template v-else-if="c.id === 'summary'">
                <RouterLink class="flex min-h-11 items-center pe-2 text-accent underline" :to="'/browse/' + i.key"><bdi>{{ i.fields?.summary }}</bdi></RouterLink>
                <SecurityTag v-if="tagged" :name="i.fields?.security?.name" />
              </template>
              <ColumnValue v-else :column="c" :issue="i" />
            </td>
          </tr>
        </tbody>
      </table>
      <ul class="grid gap-3" :class="{ 'xl:hidden': columns.length <= widest }">
        <li v-for="i in issues" :key="i.id" class="rounded border border-rule">
          <RouterLink data-result class="grid gap-2 p-3 [overflow-wrap:anywhere] hover:bg-accent-soft" :to="'/browse/' + i.key">
            <span class="font-bold text-accent underline"><bdi>{{ i.key }}</bdi> · <bdi>{{ i.fields?.summary }}</bdi></span>
            <SecurityTag v-if="tagged" :name="i.fields?.security?.name" />
          </RouterLink>
          <dl v-if="details.length" class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,7rem),1fr))] gap-2 border-t border-hair p-3 wrap-anywhere">
            <div v-for="c in details" :key="c.id" class="min-w-0">
              <dt class="text-sm text-muted"><bdi>{{ c.label }}</bdi></dt>
              <dd><ColumnValue :column="c" :issue="i" /></dd>
            </div>
          </dl>
        </li>
      </ul>
      <AppButton v-if="token" class="mt-4" :disabled="loading" @click="load(true)">{{ t('search.more') }}</AppButton>
    </template>
    <EmptyState v-else-if="!loading" :title="t('search.none')" :text="t('search.try')" />
    <LoadingSpinner v-if="loading" />
  </section>
</template>
