<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import { usePermissions } from '../projects/permissions'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import BoardCards from './BoardCards.vue'
import { everything, type Card, type Column, type Status } from './moves'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const LAST = 'gidora.project'
const limit = 1000
type Board = { value: string; label: string; id: number }
const boards = shallowRef<Board[]>([])
const columns = shallowRef<Column[]>([])
const issues = shallowRef<Card[]>([])
const backlog = computed(() => route.meta.title === 'nav.backlog')
const title = computed(() => t(route.meta.title))
const boardId = ref(0)
const next = ref<string>()
const loadingMore = ref(false)
const moreFailed = ref(false)
let signal: AbortSignal
const status = ref<'loading' | 'ready' | 'empty' | 'missing' | 'failed'>('loading')
const wanted = computed(() => String(route.query.project ?? ''))
const retry = ref(0)
const { can, failed, pending, missing: gone, loadPermissions } = usePermissions('projectKey', () => status.value === 'ready' ? wanted.value : undefined)
watch(gone, (removed) => {
  if (removed) missing()
})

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
  boardId.value = board.id
  next.value = undefined
  loadingMore.value = moreFailed.value = false
  if (backlog.value) {
    columns.value = [everything]
  } else {
    const path = { boardId: board.id }
    const [config, statuses] = await Promise.all([
      api.GET('/rest/agile/1.0/board/{boardId}/configuration', { signal, params: { path } }),
      api.GET('/rest/api/3/status', { signal }),
    ])
    if (signal.aborted) return
    if (config.response.status === 404) return missing()
    const groups = config.data?.columnConfig?.columns
    if (!groups?.length || !statuses.data) throw new Error()
    columns.value = groups.map((group, index) => {
      const held = (group.statuses ?? []).flatMap(({ id }): Status[] => statuses.data.filter((s) => s.id === id))
      return { id: held[0]?.id ?? `empty-${index}`, name: group.name ?? '', statuses: held }
    })
  }
  await readCards(signal)
}

async function readCards(signal: AbortSignal) {
  const path = { boardId: boardId.value }
  const endpoint = backlog.value ? '/rest/software/1.0/board/{boardId}/backlog' : '/rest/software/1.0/board/{boardId}/issue'
  const cards: Card[] = []
  let nextPageToken = next.value
  do {
    const query = { nextPageToken, maxResults: Math.min(100, limit - cards.length) }
    const { data, response } = await api.GET(endpoint, {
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
    if (!data.isLast && (!data.issues.length || !data.nextPageToken || nextPageToken === data.nextPageToken)) throw new Error()
    nextPageToken = data.isLast ? undefined : data.nextPageToken
  } while (!backlog.value && nextPageToken && cards.length < limit)
  next.value = nextPageToken
  issues.value = [...new Map(cards.map((card) => [card.id, card])).values()]
  status.value = 'ready'
}

async function more() {
  if (loadingMore.value) return
  const current = signal
  loadingMore.value = true
  moreFailed.value = false
  try {
    await readCards(current)
  } catch {
    if (current.aborted) return
    moreFailed.value = true
    // "Show more" is gone. "Try again" comes after the last issue.
    void catchFocus(() => document.querySelector<HTMLElement>('main li:last-child a'))
  } finally {
    if (!current.aborted) loadingMore.value = false
  }
}

function missing() {
  boards.value = boards.value.filter((b) => b.value !== wanted.value)
  status.value = 'missing'
}

watch([wanted, retry, backlog], async ([key], _, cleanup) => {
  const controller = new AbortController()
  signal = controller.signal
  cleanup(() => controller.abort())
  try {
    await load(key, controller.signal)
  } catch {
    if (!controller.signal.aborted) status.value = 'failed'
  }
}, { immediate: true })

watch([wanted, status, title], ([key, state, title]) => {
  pageTitle.value = !backlog.value && state === 'ready' ? `${title} · ${key}` : ''
})
</script>

<template>
  <PageHeader :title="title">
    <RouterLink v-if="!backlog && status === 'ready' && can('ADMINISTER_PROJECTS')" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${wanted}/columns`">{{ t('columns.title') }}</RouterLink>
  </PageHeader>
  <FormField v-if="boards.length" class="max-w-md grid-cols-1" :label="t('issue.project')">
    <SelectInput dir="auto" :model-value="wanted" :options="boards" @update:model-value="router.push({ query: { project: $event } })" />
  </FormField>
  <LoadingSpinner v-if="status === 'loading' || pending" />
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="retry++">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <EmptyState v-else-if="status === 'missing'" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <EmptyState v-else-if="status === 'empty'" :title="t('project.none')" :text="t(session.administrator ? 'project.noneAdmin' : 'project.noneMember')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/projects">{{ t('nav.projects') }}</RouterLink>
  </EmptyState>
  <template v-else>
    <p v-if="!backlog && next" class="mb-4 border-s-4 border-rule ps-3 font-bold">{{ t('board.limit') }}</p>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="loadPermissions">{{ t('error.retry') }}</AppButton></EmptyState>
    <BoardCards :key="route.meta.title + wanted" :issues="issues" :columns="columns" :board-id="boardId" :backlog="backlog" :has-more="!!next" :can-move="can('SCHEDULE_ISSUES') && (backlog || can('TRANSITION_ISSUES'))" />
    <template v-if="backlog && next">
      <EmptyState v-if="moreFailed" :title="t('error.title')" :text="t('error.text')">
        <AppButton @click="more">{{ t('error.retry') }}</AppButton>
      </EmptyState>
      <AppButton v-else @click="more">{{ t('activity.more') }}</AppButton>
      <LoadingSpinner v-if="loadingMore" />
    </template>
  </template>
</template>
