<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowReactive, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus } from '../app/focus'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import ChoiceMenu from '../ui/ChoiceMenu.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { columns, inOrder, moves, type Gadget, type Move } from './arrange'
import { readContent, type Content, type Problem } from './content'
import { forgetFields } from './fields'
import GadgetDialog from './GadgetDialog.vue'
import GadgetView from './GadgetView.vue'
import { createQueue, sharedReads } from './queue'
import { canShow, usualTitle } from './settings'

// The gadgets of one dashboard. `own` adds the controls that change them. Give it
// the ID as its key.
const props = defineProps<{ id: number; own?: boolean; ownerAtHome?: boolean }>()
const { t } = useI18n()
const layout = shallowRef<Gadget[]>()
const failed = ref(false)
const announcement = ref('')
const error = ref('')
// What each gadget shows is kept here, so moving one doesn't load it again.
const shown = shallowReactive(new Map<number, Content | Problem>())
const loading = reactive(new Set<number>())
// Their heights before a refresh, so that the page doesn't jump while it runs.
const heights = shallowReactive(new Map<number, number>())
const { formatTime } = useDates()
const refreshed = ref('')
let controller = new AbortController()
let shared = sharedReads()
const title = (g: Gadget) => {
  const usual = usualTitle(g.moduleKey, g.title)
  return usual ? t(usual) : g.title
}
const element = (id: number) => document.getElementById(`gadget-${id}`)

// Below this width, the columns stand below each other.
const wide = matchMedia('(min-width: 64rem)')
const stacked = ref(!wide.matches)
const resized = () => { stacked.value = !wide.matches }
wide.addEventListener('change', resized)

// Recheck the position before starting. A chart above may have grown.
const margin = 300
const queue = createQueue(2, (waiting) => {
  if (document.hidden) return null
  let nearby: number | null = null
  for (const id of waiting) {
    const box = element(id)?.getBoundingClientRect()
    if (!box) continue
    if (box.bottom > 0 && box.top < innerHeight) return id
    if (box.bottom > -margin && box.top < innerHeight + margin) nearby ??= id
  }
  return nearby
})
const observer = new IntersectionObserver(queue.resume, { rootMargin: `${margin}px` })
function load(gadgets: Gadget[]) {
  const { signal } = controller
  queue.add(gadgets.map((g) => [g.id, async () => {
    loading.add(g.id)
    const content = await readContent(props.id, g, signal, shared)
    if (signal.aborted) return
    shown.set(g.id, content)
    heights.delete(g.id)
    loading.delete(g.id)
  }]))
}
function retry(g: Gadget) {
  shared = sharedReads()
  shown.delete(g.id)
  load([g])
}
function stop() {
  observer.disconnect()
  queue.clear()
  controller.abort()
  controller = new AbortController()
  loading.clear()
}
onBeforeUnmount(() => {
  latest++
  wide.removeEventListener('change', resized)
  document.removeEventListener('visibilitychange', visibility)
  stop()
})

let latest = 0
let needsLayout = true
/** Reads the arrangement before queuing new gadgets. */
async function read() {
  needsLayout = true
  if (document.hidden) return
  const mine = ++latest
  failed.value = false
  let gadgets: readonly Gadget[] | undefined
  try {
    gadgets = (await api.GET('/rest/api/3/dashboard/{dashboardId}/gadget', { signal: controller.signal, params: { path: { dashboardId: props.id } } })).data?.gadgets
  } catch {
    // Handled below, like an answer without data.
  }
  if (mine !== latest) return
  needsLayout = false
  if (!gadgets) {
    stop()
    shown.clear()
    layout.value = undefined
    failed.value = true
    return
  }
  layout.value = inOrder([...gadgets])
  if (!layout.value.length) refreshed.value = ''
  else if (!refreshed.value) refreshed.value = new Date().toISOString()
  await nextTick()
  if (mine !== latest) return
  observe()
}
function observe() {
  observer.disconnect()
  queue.clear()
  const waiting = layout.value?.filter((g) => !shown.has(g.id) && !loading.has(g.id)) ?? []
  for (const g of waiting) {
    const node = element(g.id)
    if (node) observer.observe(node)
  }
  load(waiting)
}
function reload() {
  if (document.hidden) return
  stop()
  shared = sharedReads()
  for (const id of shown.keys()) heights.set(id, element(id)?.offsetHeight ?? 0)
  shown.clear()
  refreshed.value = ''
  error.value = announcement.value = ''
  forgetFields()
  void read()
}
let hiddenAt = 0
function visibility() {
  if (document.hidden) {
    latest++
    hiddenAt = Date.now()
    stop()
    return
  }
  const stale = hiddenAt && Date.now() - hiddenAt >= 5 * 60_000
  hiddenAt = 0
  if (needsLayout || !layout.value || stale) reload()
  else observe()
}
onMounted(() => {
  document.addEventListener('visibilitychange', visibility)
  reload()
})

const grid = computed(() => columns(layout.value ?? []))
const pending = computed(() => !!layout.value?.some((g) => loading.has(g.id)))

const chosen = shallowRef<Gadget>()
const editing = ref(false)
const removing = ref(false)
function edit(g?: Gadget) {
  chosen.value = g
  editing.value = true
}
type Action = Move | 'edit' | 'remove'
function actions(g: Gadget) {
  const to = moves(layout.value ?? [], g.id, stacked.value)
  return ([
    ['edit', 'dashboard.editGadget', canShow(g.moduleKey)], ['up', 'fields.up', to.up], ['down', 'fields.down', to.down],
    ['before', 'dashboard.before', to.before], ['after', 'dashboard.after', to.after], ['remove', 'dashboard.removeGadget', true],
  ] as [Action, string, unknown][]).flatMap(([value, label, there]) => there ? [{ value, label: t(label) }] : [])
}
function act(g: Gadget, action: Action) {
  error.value = announcement.value = ''
  if (action === 'edit') edit(g)
  else if (action === 'remove') {
    chosen.value = g
    removing.value = true
  } else void move(g, action)
}

let busy = false
async function move(g: Gadget, by: Move) {
  const position = moves(layout.value ?? [], g.id, stacked.value)[by]
  if (busy || !position) return
  busy = true
  let ok = false
  try {
    const { response } = await api.PUT('/rest/api/3/dashboard/{dashboardId}/gadget/{gadgetId}', { params: { path: { dashboardId: props.id, gadgetId: g.id } }, body: { position } })
    ok = response.ok
  } catch {
    // Said below.
  }
  // Also after a failure: someone may have changed the dashboard on another page.
  await read()
  busy = false
  const column = grid.value.findIndex((c) => c.some((x) => x.id === g.id))
  if (!ok || column < 0) {
    error.value = t('issue.saveFailed')
  } else {
    const list = stacked.value ? grid.value.flat() : grid.value[column]!
    const place = { title: isolate(title(g)), position: list.findIndex((x) => x.id === g.id) + 1, count: list.length }
    announcement.value = stacked.value ? t('dashboard.movedDown', place) : t('dashboard.moved', { ...place, column: column + 1 })
  }
  await nextTick()
  await catchFocus(() => element(g.id)?.querySelector<HTMLElement>('[aria-haspopup=menu]'))
  element(g.id)?.scrollIntoView({ block: 'nearest' })
}

async function saved(id: number, added: boolean) {
  stop()
  shared = sharedReads()
  shown.delete(id)
  await read()
  const g = layout.value?.find((x) => x.id === id)
  if (!g || !added) return
  // The dialog gives the focus back to its button first.
  requestAnimationFrame(() => {
    element(id)?.querySelector('h2')?.focus()
    element(id)?.scrollIntoView({ block: 'nearest' })
  })
}

async function remove() {
  const g = chosen.value
  if (busy || !g) return
  busy = true
  error.value = ''
  try {
    const { response } = await api.DELETE('/rest/api/3/dashboard/{dashboardId}/gadget/{gadgetId}', { params: { path: { dashboardId: props.id, gadgetId: g.id } } })
    // 404: it was removed on another page, which is just as good.
    if (!response.ok && response.status !== 404) throw new Error()
    removing.value = false
    announcement.value = t('dashboard.removed', { title: isolate(title(g)) })
    const at = layout.value?.findIndex((x) => x.id === g.id) ?? 0
    shown.delete(g.id)
    await read()
    const next = layout.value?.[Math.min(at, layout.value.length - 1)]
    void catchFocus(() => (next && element(next.id)?.querySelector('h2')) || document.querySelector<HTMLElement>('main h1'))
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy = false
  }
}
</script>

<template>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="reload">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!layout" />
  <template v-else>
    <div class="mb-4 flex flex-wrap items-center gap-2">
      <AppButton v-if="own" variant="primary" @click="edit()">{{ t('dashboard.addGadget') }}</AppButton>
      <AppButton v-if="layout.length" @click="reload">{{ t('dashboard.reload') }}</AppButton>
      <p v-if="layout.length && refreshed" class="text-sm text-muted">{{ t('dashboard.refreshed', { time: isolate(formatTime(refreshed)) }) }}</p>
      <p role="status" class="text-muted">{{ pending ? t('state.loading') : '' }}</p>
    </div>
    <p role="status" class="sr-only">{{ announcement }}</p>
    <p role="alert" class="mb-3 font-bold text-accent empty:hidden">{{ removing ? '' : error }}</p>
    <EmptyState v-if="!layout.length" :title="t('dashboard.empty')" :text="own ? t('dashboard.emptyOwn') : undefined" />
    <div class="grid gap-4" :class="['', 'lg:grid-cols-2', 'lg:grid-cols-3'][grid.length - 1]">
      <div v-for="(column, index) in grid" :key="index" class="grid min-w-0 grid-cols-1 content-start gap-4 max-lg:empty:hidden">
        <GadgetView v-for="g in column" :id="`gadget-${g.id}`" :key="g.id" :title="title(g)" :state="shown.get(g.id)" :busy="loading.has(g.id)" :own="own || ownerAtHome" :style="heights.has(g.id) && { minHeight: heights.get(g.id) + 'px' }" @retry="retry(g)">
          <ChoiceMenu v-if="own" icon="more" :label="t('dashboard.gadgetActions', { title: isolate(title(g)) })" :options="actions(g)" @choose="act(g, $event)" />
        </GadgetView>
      </div>
    </div>
  </template>
  <template v-if="own">
    <GadgetDialog v-model:open="editing" :dashboard="id" :gadget="chosen" @saved="saved" />
    <AppDialog v-model:open="removing" :title="t('dashboard.removeTitle')">
      <p class="mb-3 font-bold wrap-anywhere"><bdi>{{ chosen && title(chosen) }}</bdi></p>
      <p>{{ t('dashboard.removeText') }}</p>
      <p role="alert" class="font-bold text-accent">{{ error }}</p>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" @click="remove">{{ t('dashboard.removeGadget') }}</AppButton>
      </template>
    </AppDialog>
  </template>
</template>
