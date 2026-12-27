<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowReactive, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { catchFocus } from '../app/focus'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import ChoiceMenu from '../ui/ChoiceMenu.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import { columns, inOrder, moves, type Gadget, type Move } from './arrange'
import { readContent, type Content, type Problem } from './content'
import { readFields } from './fields'
import GadgetDialog from './GadgetDialog.vue'
import GadgetView from './GadgetView.vue'
import { createQueue } from './queue'
import { canShow, usualTitle } from './settings'

// The gadgets of one dashboard. `own` adds the controls that change them. Give it
// the ID as its key.
const props = defineProps<{ id: number; own?: boolean }>()
const { t } = useI18n()
const layout = shallowRef<Gadget[]>()
const failed = ref(false)
const announcement = ref('')
const error = ref('')
// What each gadget shows is kept here, so moving one doesn't load it again.
const shown = shallowReactive(new Map<number, Content | Problem>())
const loading = reactive(new Set<number>())
const running = new Map<number, AbortController>()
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

// A dashboard can have 50 gadgets, and each one sends a few requests.
const queue = createQueue(3, (waiting) => waiting.find((id) => {
  const box = element(id)?.getBoundingClientRect()
  return box && box.bottom > 0 && box.top < innerHeight
}))
function load(gadgets: Gadget[]) {
  for (const { id } of gadgets) {
    running.get(id)?.abort()
    loading.add(id)
  }
  queue.add(gadgets.map((g) => [g.id, async () => {
    const controller = new AbortController()
    running.set(g.id, controller)
    const content = await readContent(props.id, g, controller.signal)
    if (controller.signal.aborted) return
    shown.set(g.id, content)
    loading.delete(g.id)
  }]))
}
function retry(g: Gadget) {
  shown.delete(g.id)
  load([g])
}
onBeforeUnmount(() => {
  wide.removeEventListener('change', resized)
  queue.clear()
  for (const controller of running.values()) controller.abort()
})

let latest = 0
/** Reads the arrangement, and what new gadgets show, or all of them. */
async function read(all = false) {
  const mine = ++latest
  failed.value = false
  let gadgets: readonly Gadget[] | undefined
  try {
    gadgets = (await api.GET('/rest/api/3/dashboard/{dashboardId}/gadget', { params: { path: { dashboardId: props.id } } })).data?.gadgets
  } catch {
    // Handled below, like an answer without data.
  }
  if (mine !== latest) return
  if (!gadgets) {
    if (layout.value) error.value = t('dashboard.notRead')
    else failed.value = true
    return
  }
  layout.value = inOrder([...gadgets])
  await nextTick()
  load(layout.value.filter((g) => all || (!shown.has(g.id) && !loading.has(g.id))))
}
function reload() {
  error.value = announcement.value = ''
  readFields(true).catch(() => {}) // A gadget that needs the fields says so itself.
  void read(true)
}
onMounted(reload)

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
  shown.delete(id)
  await read()
  const g = layout.value?.find((x) => x.id === id)
  if (!g) return
  load([g])
  if (!added) return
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
    running.get(g.id)?.abort()
    loading.delete(g.id)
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
      <p role="status" class="text-muted">{{ pending ? t('state.loading') : '' }}</p>
    </div>
    <p role="status" class="sr-only">{{ announcement }}</p>
    <p role="alert" class="mb-3 font-bold text-accent empty:hidden">{{ removing ? '' : error }}</p>
    <EmptyState v-if="!layout.length" :title="t('dashboard.empty')" :text="own ? t('dashboard.emptyOwn') : undefined" />
    <div class="grid gap-4" :class="['', 'lg:grid-cols-2', 'lg:grid-cols-3'][grid.length - 1]">
      <div v-for="(column, index) in grid" :key="index" class="grid min-w-0 grid-cols-1 content-start gap-4 max-lg:empty:hidden">
        <GadgetView v-for="g in column" :id="`gadget-${g.id}`" :key="g.id" :title="title(g)" :state="shown.get(g.id)" :busy="loading.has(g.id)" :own="own" @retry="retry(g)">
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
