<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import { useNames } from '../issues/names'
import { usePermissions } from '../projects/permissions'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import BoardCards from './BoardCards.vue'
import SprintDialog from './SprintDialog.vue'
import SprintHeader from './SprintHeader.vue'
import type { EstimateField, Sums } from './estimates'
import { openSprints, sprintActions, type Sprint, type SprintAction } from './sprints'
import { everything, type Card, type Column, type Status } from './moves'

const { t } = useI18n()
const name = useNames()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const LAST = 'gidora.project'
type Board = { value: string; label: string; id: number }
const boards = shallowRef<Board[]>([])
const columns = shallowRef<Column[]>([])
const issues = shallowRef<Card[]>([])
const transitionIds = shallowRef(new Set<string>())
const backlog = computed(() => route.meta.title === 'nav.backlog')
const title = computed(() => t(route.meta.title))
const boardId = ref(0)
// Up to this many issues a board loads at once. A larger one has pages in each column.
const limit = 1000
// By column. A backlog without sprints and a small board have one list, under the ID of `everything`.
const next = ref<Record<string, string | undefined>>({})
const large = ref(false)
// Issues on the server by status. Only a large board needs them.
const counts = shallowRef<Record<string, number>>({})
const outside = shallowRef<Status[]>([])
const loadingMore = ref<Record<string, boolean>>({})
const moreFailed = ref<Record<string, boolean>>({})
const sprints = shallowRef<Sprint[]>([])
const hasSprints = ref(false)
const withoutFinished = ref(false)
const estimate = shallowRef<EstimateField>()
// Empty when they couldn't be read again, because old ones would be wrong.
const sums = shallowRef<Sums>()
const active = computed(() => sprints.value.find((s) => s.state === 'active'))
let signal: AbortSignal
const status = ref<'loading' | 'ready' | 'empty' | 'missing' | 'failed'>('loading')
const wanted = computed(() => String(route.query.project ?? ''))
const retry = ref(0)
const { can, failed, pending, missing: gone, loadPermissions } = usePermissions('projectKey', () => status.value === 'ready' ? wanted.value : undefined)
watch(gone, (removed) => {
  if (removed) missing()
})

const readColumns = (key: string, signal: AbortSignal) =>
  api.GET('/rest/gidora/1/project/{projectIdOrKey}/board-columns', { signal, params: { path: { projectIdOrKey: key } } })

const readEstimates = (key: string, signal: AbortSignal) =>
  api.GET('/rest/gidora/1/project/{projectIdOrKey}/backlog-estimates', { signal, params: { path: { projectIdOrKey: key } } })

let refresh = 0
async function refreshMoves() {
  if (backlog.value) return
  void loadPermissions()
  await recount()
}

/** Reads what can change with a move: the sums and, on the board, which cards can move. */
async function recount() {
  const current = signal
  const request = ++refresh
  let fresh: Sums | undefined
  try {
    const board = backlog.value ? undefined : await readColumns(wanted.value, current)
    const { data, response } = board ?? await readEstimates(wanted.value, current)
    if (current.aborted || refresh !== request) return
    if (response.status === 404) return missing()
    if (board?.data) transitionIds.value = new Set(board.data.transitionIssueIds)
    fresh = data?.estimates?.sums
  } catch {
    // Keep the cards, the message and queued moves. The server checks each move.
    if (current.aborted || refresh !== request) return
  }
  sums.value = fresh
}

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

async function load(key: string, signal: AbortSignal, quiet = false) {
  if (!quiet) status.value = 'loading'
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
  const path = { boardId: board.id }
  const { data: current, response } = await api.GET('/rest/agile/1.0/board/{boardId}', { signal, params: { path } })
  if (signal.aborted) return
  if (response.status === 404) return missing()
  if (!current) throw new Error()
  const planned = (current as { type?: string }).type === 'scrum'
  const [open, settings, estimates] = await Promise.all([
    planned ? openSprints(board.id, signal) : [],
    backlog.value ? api.GET('/rest/gidora/1/project/{projectIdOrKey}/backlog-settings', { signal, params: { path: { projectIdOrKey: key } } }) : undefined,
    backlog.value ? readEstimates(key, signal) : undefined,
  ])
  if (signal.aborted) return
  if (settings?.response.status === 404) return missing()
  if (settings && !settings.data || estimates && !estimates.data) throw new Error()
  let counted = estimates?.data?.estimates
  let lists: Column[] = [everything]
  let many = false
  let without: Status[] = []
  let totals: Record<string, number> = {}
  if (backlog.value) {
    if (planned) lists = [...open, { id: 0, name: t('nav.backlog') }].map(({ id, name }) => ({ id: `sprint-${id}`, name, statuses: [], place: id }))
  } else {
    const { data, response } = await readColumns(key, signal)
    if (signal.aborted) return
    if (response.status === 404) return missing()
    if (!data?.columns.length) throw new Error()
    transitionIds.value = new Set(data.transitionIssueIds)
    counted = data.estimates
    totals = data.counts
    many = Object.values(totals).reduce((sum, count) => sum + count, 0) > limit
    without = data.statuses.filter((s) => !data.columns.some((c) => c.statuses.includes(s.id!)))
    lists = data.columns.map(({ name, statuses, min, max }, index) => {
      const held = data.statuses.filter((s) => statuses.includes(s.id!))
      return { id: held[0]?.id ?? `empty-${index}`, name, statuses: held, min, max }
    })
  }
  const paged = backlog.value ? lists : many ? lists.filter((c) => c.statuses.length) : [everything]
  const pages = await Promise.all(paged.map((column) => read(column, signal, undefined, counted?.field)))
  if (signal.aborted) return
  const found = pages.filter((page) => page !== undefined)
  if (found.length < pages.length) {
    // On a board with sprints, one of them may have been deleted just now.
    if (planned) throw new Error()
    return missing()
  }
  refresh++
  estimate.value = counted?.field
  sums.value = counted?.sums
  hasSprints.value = planned
  sprints.value = open
  withoutFinished.value = settings?.data?.withoutFinished ?? false
  columns.value = lists
  large.value = many
  counts.value = totals
  outside.value = without
  next.value = Object.fromEntries(found.map((page) => [page.id, page.token]))
  loadingMore.value = {}
  moreFailed.value = {}
  issues.value = unique(found.flatMap((page) => page.cards))
  version.value++
  status.value = 'ready'
}
const unique = (cards: Card[]) => [...new Map(cards.map((card) => [card.id, card])).values()]

/** Reads the next page of a list, or nothing if it's gone. */
async function read({ id, place, statuses }: Column, signal: AbortSignal, token?: string, field = estimate.value) {
  const endpoint = backlog.value ? '/rest/software/1.0/board/{boardId}/backlog' : '/rest/software/1.0/board/{boardId}/issue'
  const cards: Card[] = []
  let nextPageToken = token
  do {
    const query = { nextPageToken, maxResults: 100 }
    // The contract types fields as empty objects. Send the names as a comma-separated list.
    const querySerializer = () => {
      const params = new URLSearchParams({ maxResults: String(query.maxResults), fields: 'summary,status,issuetype,priority,assignee,security' + (field ? `,${field.id}` : '') })
      if (query.nextPageToken) params.set('nextPageToken', query.nextPageToken)
      if (!backlog.value) for (const status of statuses) params.append('status', status.id!)
      return params.toString()
    }
    const { data, response } = place
      ? await api.GET('/rest/software/1.0/sprint/{sprintId}/issue', { signal, params: { path: { sprintId: place }, query }, querySerializer })
      : !backlog.value && id
        ? await api.GET('/rest/gidora/1/project/{projectIdOrKey}/board-issues', { signal, params: { path: { projectIdOrKey: wanted.value }, query: { ...query, status: [] } }, querySerializer })
        : await api.GET(endpoint, { signal, params: { path: { boardId: boardId.value }, query }, querySerializer })
    if (signal.aborted || response.status === 404) return
    if (!data?.issues) throw new Error()
    cards.push(...data.issues.map((card) => ({ ...card, place })))
    if (!data.isLast && (!data.issues.length || !data.nextPageToken || nextPageToken === data.nextPageToken)) throw new Error()
    nextPageToken = data.isLast ? undefined : data.nextPageToken
  } while (!backlog.value && !id && nextPageToken)
  return { id, cards, token: nextPageToken }
}

async function more(column: Column) {
  const { id } = column
  if (loadingMore.value[id]) return
  const current = signal
  loadingMore.value[id] = true
  moreFailed.value[id] = false
  try {
    const page = await read(column, current, next.value[id])
    if (current.aborted) return
    if (!page) {
      if (!column.place) return missing()
      throw new Error()
    }
    next.value[id] = page.token
    issues.value = unique(page.cards)
  } catch {
    if (current.aborted) return
    moreFailed.value[id] = true
    // "Show more" is gone. "Try again" comes after the last issue.
    void catchFocus(() => document.querySelector<HTMLElement>(`[data-column="${id}"] li:last-child a`))
  } finally {
    if (!current.aborted) loadingMore.value[id] = false
  }
}

const version = ref(0)
const notice = ref('')
const acting = ref(false)
const action = ref<SprintAction>('create')
const chosen = shallowRef<Sprint>()
const mayManage = computed(() => can('MANAGE_SPRINTS_PERMISSION'))
function act(what: SprintAction, sprint?: Sprint) {
  action.value = what
  chosen.value = sprint
  acting.value = true
}
// Every list may be different now. Read them all, but leave the page as it is until then.
let after: { notice: string; id: number; step?: number } | undefined
function acted(what: SprintAction, { id, name }: { id: number; name: string }) {
  after = { notice: t(sprintActions[what].done, { name }), id }
  retry.value++
}

// Changes without a dialog. The page is busy until it shows the result, so that
// a second click can't act on the old order.
const busy = ref(false)
const failure = ref('')
async function change(send: () => Promise<{ response: Response }>, done: typeof after) {
  if (busy.value) return
  const current = signal
  busy.value = true
  failure.value = ''
  let code = 0
  try {
    code = (await send()).response.status
  } catch {
    // Reported below.
  }
  if (current.aborted) return
  if (code === 204) {
    after = done
    retry.value++
    return
  }
  busy.value = false
  failure.value = t(code === 403 ? 'sprint.denied' : code >= 400 && code < 500 ? 'sprint.failed' : 'error.text')
}
const showFinished = (show: boolean) => change(
  () => api.PUT('/rest/gidora/1/project/{projectIdOrKey}/backlog-settings', { params: { path: { projectIdOrKey: wanted.value } }, body: { withoutFinished: !show } }),
  { notice: t(show ? 'backlog.finishedShown' : 'backlog.finishedHidden'), id: 0 },
)

/** The sprint that s swaps places with when it goes one step up or down. */
function neighbour(s: Sprint, step: number) {
  const other = sprints.value[sprints.value.indexOf(s) + step]
  return s.state === 'future' && other?.state === 'future' ? other : undefined
}
const steps = (s: Sprint) => ([-1, 1] as const).filter((step) => mayManage.value && neighbour(s, step))
function move(s: Sprint, step: number) {
  const other = neighbour(s, step)
  if (!other) return
  void change(
    () => api.POST('/rest/agile/1.0/sprint/{sprintId}/swap', { params: { path: { sprintId: s.id } }, body: { sprintToSwapWith: other.id } }),
    { notice: t(step < 0 ? 'sprint.movedUp' : 'sprint.movedDown', { name: s.name }), id: s.id, step },
  )
}

function missing() {
  boards.value = boards.value.filter((b) => b.value !== wanted.value)
  status.value = 'missing'
}

watch([wanted, retry, backlog], async ([key], _, cleanup) => {
  const controller = new AbortController()
  signal = controller.signal
  cleanup(() => controller.abort())
  const done = after
  after = undefined
  notice.value = done?.notice ?? ''
  failure.value = ''
  try {
    await load(key, controller.signal, !!done)
    if (!done || controller.signal.aborted) return
    await nextTick()
    // At the first or last place, the button that was used is gone.
    const section = `[data-column="sprint-${done.id}"]`
    void catchFocus(() => document.querySelector<HTMLElement>(`${section} [data-step="${done.step}"]`) ?? document.querySelector<HTMLElement>(`${section} h2`) ?? document.querySelector<HTMLElement>('main h1'))
  } catch {
    if (!controller.signal.aborted) status.value = 'failed'
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}, { immediate: true })

watch([wanted, status, title], ([key, state, title]) => {
  pageTitle.value = !backlog.value && state === 'ready' ? `${title} · ${key}` : ''
})
</script>

<template>
  <PageHeader :title="title">
    <RouterLink v-if="!backlog && status === 'ready' && can('ADMINISTER_PROJECTS')" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${wanted}/columns`">{{ t('columns.title') }}</RouterLink>
    <RouterLink v-if="status === 'ready' && can('ADMINISTER_PROJECTS')" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${wanted}/estimates`">{{ t('estimate.title') }}</RouterLink>
    <RouterLink v-if="backlog && status === 'ready' && hasSprints" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${wanted}/sprints`">{{ t('sprint.closedTitle') }}</RouterLink>
    <AppButton v-if="backlog && status === 'ready' && mayManage" @click="act('create')">{{ t('sprint.create') }}</AppButton>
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
    <p v-if="large" class="mb-4 border-s-4 border-rule ps-3 font-bold">
      {{ t('board.limit') }}
      <RouterLink class="inline-flex min-h-11 items-center text-accent underline" :to="{ path: '/search', query: { jql: `project = &quot;${wanted}&quot;` } }">{{ t('nav.search') }}</RouterLink>
    </p>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="loadPermissions">{{ t('error.retry') }}</AppButton></EmptyState>
    <EmptyState v-if="!backlog && hasSprints && !active" :title="t('sprint.none')" :text="t('sprint.noneText')">
      <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/backlog', query: $route.query }">{{ t('nav.backlog') }}</RouterLink>
    </EmptyState>
    <template v-else>
      <SprintHeader v-if="!backlog && active" :sprint="active" :actions="mayManage ? ['complete'] : []" @act="act($event, active)" />
      <div v-if="backlog && hasSprints && (withoutFinished || mayManage)" class="mb-4 flex flex-wrap items-center gap-3">
        <p v-if="withoutFinished" class="max-w-prose">{{ t('backlog.leftOut') }}</p>
        <AppButton v-if="mayManage" @click="showFinished(withoutFinished)">{{ t(withoutFinished ? 'backlog.showFinished' : 'backlog.leaveOut') }}</AppButton>
      </div>
      <p role="alert" class="font-bold text-accent">{{ failure }}</p>
      <BoardCards :key="version" :issues="issues" :columns="columns" :board-id="boardId" :backlog="backlog" :counts="large ? counts : undefined" :outside="outside" :sprints="hasSprints" :notice="notice"
        :has-more="Object.fromEntries(columns.map((c) => [c.id, !!next[c.id]]))"
        :schedule="can('SCHEDULE_ISSUES')" :transition-all="can('TRANSITION_ISSUES')" :transition-ids="transitionIds"
        :estimate="estimate" :sums="sums" :may-estimate="backlog && !!estimate && can('EDIT_ISSUES')" @refresh="refreshMoves" @changed="estimate && recount()">
        <template #header="{ column, count, estimate: sum }">
          <template v-for="s in sprints" :key="s.id">
            <SprintHeader v-if="s.id === column.place" :sprint="s" :count="count" :estimate="sum" :actions="mayManage ? [s.state === 'active' ? 'complete' : 'start', 'edit', 'delete'] : []" :steps="steps(s)" @act="act($event, s)" @move="move(s, $event)" />
          </template>
        </template>
        <template #after="{ column }">
          <div v-if="next[column.id]" class="mt-4">
            <EmptyState v-if="moreFailed[column.id]" :title="t('error.title')" :text="t('error.text')">
              <AppButton @click="more(column)">{{ t('error.retry') }}</AppButton>
            </EmptyState>
            <AppButton v-else :aria-label="column.name ? `${t('activity.more')} · ${backlog ? column.name : name('status', column.name)}` : undefined" @click="more(column)">{{ t('activity.more') }}</AppButton>
            <LoadingSpinner v-if="loadingMore[column.id]" />
          </div>
        </template>
      </BoardCards>
    </template>
  </template>
  <SprintDialog v-model:open="acting" :action="action" :sprint="chosen" :sprints="sprints" :project="wanted" :board-id="boardId" :first="!hasSprints" :without-finished="withoutFinished" @done="acted" />
</template>
