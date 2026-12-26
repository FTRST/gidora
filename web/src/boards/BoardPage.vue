<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { pageTitle } from '../app/title'
import { useNames } from '../issues/names'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'

const { t } = useI18n()
const name = useNames()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const LAST = 'gidora.project'
const limit = 1000
type Board = { value: string; label: string; id: number }
type Card = Schemas['SoftwareIssueBean']
type Column = { name: string; cards: Card[] }
const boards = shallowRef<Board[]>([])
const columns = shallowRef<Column[]>([])
const active = ref(0)
const limited = ref(false)
const status = ref<'loading' | 'ready' | 'empty' | 'missing' | 'failed'>('loading')
const wanted = computed(() => String(route.query.project ?? ''))
const retry = ref(0)

async function list(signal: AbortSignal) {
  const all: Board[] = []
  for (;;) {
    const { data } = await api.GET('/rest/agile/1.0/board', { signal, params: { query: { startAt: all.length, maxResults: 100 } } })
    if (!data?.values) throw new Error()
    for (const b of data.values) {
      const key = b.location?.projectKey
      if (!key || !b.id) throw new Error()
      all.push({ value: key, label: `${b.name} (${key})`, id: b.id })
    }
    if (data.isLast || !data.values.length) return all
  }
}

async function load(key: string, signal: AbortSignal) {
  status.value = 'loading'
  active.value = 0
  if (!boards.value.length) {
    const all = await list(signal)
    if (signal.aborted) return
    boards.value = all
  }
  const project = key || localStorage.getItem(LAST)
  let board = boards.value.find((b) => b.value === project)
  if (!board && project) {
    // A bookmark or the last choice can still have a former project key.
    const { data } = await api.GET('/rest/agile/1.0/board', { signal, params: { query: { projectKeyOrId: project } } })
    if (signal.aborted) return
    if (!data?.values) throw new Error()
    board = boards.value.find((b) => b.id === data.values?.[0]?.id)
  }
  if (!key) board ??= boards.value[0]
  if (!board) {
    status.value = key ? 'missing' : 'empty'
    return
  }
  if (key !== board.value) {
    await router.replace({ query: { project: board.value } })
    return
  }
  localStorage.setItem(LAST, key)
  const path = { boardId: board.id }
  const config = await api.GET('/rest/agile/1.0/board/{boardId}/configuration', { signal, params: { path } })
  if (signal.aborted) return
  if (config.response.status === 404) return missing()
  const groups = config.data?.columnConfig?.columns
  if (!groups?.length) throw new Error()
  const cards: Card[] = []
  let nextPageToken: string | undefined
  for (;;) {
    const query = { nextPageToken, maxResults: Math.min(100, limit - cards.length) }
    const { data, response } = await api.GET('/rest/software/1.0/board/{boardId}/issue', {
      signal, params: { path, query },
      // The contract types fields as empty objects. Send the names as a comma-separated list.
      querySerializer: () => {
        const params = new URLSearchParams({ maxResults: String(query.maxResults), fields: 'summary,status,issuetype,priority,assignee' })
        if (query.nextPageToken) params.set('nextPageToken', query.nextPageToken)
        return params.toString()
      },
    })
    if (signal.aborted) return
    if (response.status === 404) return missing()
    if (!data?.issues) throw new Error()
    cards.push(...data.issues)
    if (data.isLast || cards.length >= limit) {
      limited.value = cards.length > limit || !data.isLast
      break
    }
    if (!data.issues.length || !data.nextPageToken || nextPageToken === data.nextPageToken) throw new Error()
    nextPageToken = data.nextPageToken
  }
  const shown = cards.slice(0, limit)
  columns.value = groups.map((group) => ({
    name: group.name ?? '',
    cards: shown.filter((card) => group.statuses?.some((s) => s.id === card.fields?.status?.id)),
  }))
  status.value = 'ready'
}

function missing() {
  boards.value = boards.value.filter((b) => b.value !== wanted.value)
  status.value = 'missing'
}

watch([wanted, retry], async ([key], _, cleanup) => {
  const controller = new AbortController()
  cleanup(() => controller.abort())
  try {
    await load(key, controller.signal)
  } catch {
    if (!controller.signal.aborted) status.value = 'failed'
  }
}, { immediate: true })

watch([wanted, status, () => t('nav.board')], ([key, state, title]) => {
  pageTitle.value = state === 'ready' ? `${title} · ${key}` : ''
})
</script>

<template>
  <PageHeader :title="t('nav.board')" />
  <FormField v-if="boards.length" class="max-w-md grid-cols-1" :label="t('issue.project')">
    <SelectInput dir="auto" :model-value="wanted" :options="boards" @update:model-value="router.push({ query: { project: $event } })" />
  </FormField>
  <LoadingSpinner v-if="status === 'loading'" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="retry++">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <EmptyState v-else-if="status === 'missing'" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <EmptyState v-else-if="status === 'empty'" :title="t('project.none')" :text="t(session.administrator ? 'project.noneAdmin' : 'project.noneMember')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/projects">{{ t('nav.projects') }}</RouterLink>
  </EmptyState>
  <template v-else>
    <p v-if="columns.every((column) => !column.cards.length)" class="mb-4 text-muted">{{ t('board.start') }}</p>
    <p v-if="limited" class="mb-4 border-s-4 border-rule ps-3 font-bold">{{ t('board.limit') }}</p>
    <div class="mb-4 flex flex-wrap gap-2 md:hidden">
      <AppButton v-for="(column, index) in columns" :key="column.name" :aria-pressed="active === index"
        class="grow aria-pressed:border-selected-rule aria-pressed:bg-selected aria-pressed:text-selected-ink aria-pressed:underline"
        @click="active = index">{{ name(column.name) }} ({{ column.cards.length }})</AppButton>
    </div>
    <div class="grid gap-4 md:grid-cols-3">
      <section v-for="(column, index) in columns" :key="column.name" :class="{ 'max-md:hidden': index !== active }" class="min-w-0">
        <h2 class="mb-3 flex items-center justify-between gap-2 border-b-4 border-rule py-2">
          {{ name(column.name) }} <span class="rounded bg-tag px-2">{{ column.cards.length }}</span>
        </h2>
        <EmptyState v-if="!column.cards.length" :title="t('board.empty')" />
        <ul v-else class="grid gap-3">
          <li v-for="card in column.cards" :key="card.id">
            <RouterLink :to="`/browse/${card.key}`" draggable="false" class="group grid gap-2 rounded border border-hair p-3 wrap-anywhere hover:border-accent">
              <span class="font-bold text-accent group-hover:underline"><bdi>{{ card.key }}</bdi></span>
              <span class="text-lg font-bold leading-tight"><bdi>{{ card.fields?.summary }}</bdi></span>
              <span class="flex flex-wrap gap-2 text-sm">
                <span class="rounded bg-tag px-2"><span class="sr-only">{{ t('issue.type') }} </span>{{ name(card.fields?.issuetype?.name) }}</span>
                <span class="rounded bg-tag px-2"><span class="sr-only">{{ t('issue.priority') }} </span>{{ name(card.fields?.priority?.name) }}</span>
              </span>
              <span class="text-muted"><span class="sr-only">{{ t('issue.assignee') }} </span><bdi>{{ card.fields?.assignee?.displayName ?? t('issue.nobody') }}</bdi></span>
            </RouterLink>
          </li>
        </ul>
      </section>
    </div>
  </template>
</template>
