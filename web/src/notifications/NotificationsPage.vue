<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus, showMore } from '../app/focus'
import SecurityTag from '../issues/SecurityTag.vue'
import { useNames } from '../issues/names'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import { useNotificationCount } from './count'

type Notification = Schemas['GidoraNotification']
/** `fresh`: it was unread when it was loaded. Such rows stay together, so that
 * nothing moves when they are read somewhere else. */
type Row = Notification & { fresh: boolean }
type Entry = { first: Row; events: Row[]; read: boolean }
const path = '/rest/gidora/1/notifications'
const { t } = useI18n()
const { formatTime } = useDates()
const name = useNames()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const notifications = useNotificationCount()
const unread = computed(() => route.query.unread === 'true')
const list = useTemplateRef<HTMLElement>('list')
const rows = ref<Row[]>([])
const cursor = ref<string>()
const busy = ref(false)
const failure = ref<'missing' | 'failed'>()
const arrived = ref(false)
const heading = () => document.querySelector<HTMLElement>('main h1')

const entries = computed(() => {
  const groups: Entry[] = []
  for (const row of rows.value) {
    const last = groups.at(-1)
    if (!row.bulkIds && row.fresh && last?.first.fresh && !last.first.bulkIds && last.first.issueKey === row.issueKey) last.events.push(row)
    else groups.push({ first: row, events: [row], read: true })
  }
  for (const entry of groups) entry.read = entry.events.every((row) => row.read)
  return groups
})

function destination(entry: Entry) {
  if (entry.first.bulkIds) return '/search?jql=' + encodeURIComponent('id in (' + entry.first.bulkIds.join(',') + ')')
  const comment = entry.events.find((row) => row.commentId)
  return `/browse/${entry.first.issueKey}` + (comment ? `#comment-${comment.commentId}` : '')
}

let newest: Row | undefined
let version = 0
onBeforeUnmount(() => version++)

function fail(status?: number) {
  failure.value = status === 404 ? 'missing' : 'failed'
  newest = undefined
  rows.value = []
  cursor.value = undefined
  arrived.value = false
  void catchFocus(heading)
}

async function load(more = false) {
  if (busy.value) return
  const mine = ++version
  busy.value = true
  failure.value = undefined
  const query = { unread: unread.value, cursor: more ? cursor.value : undefined }
  try {
    const { data, response } = await api.GET(path, { params: { query } })
    if (mine !== version) return
    if (!data) return fail(response.status)
    const loaded = data.values.map((row) => ({ ...row, fresh: !row.read }))
    rows.value = more ? [...rows.value, ...loaded] : loaded
    cursor.value = data.nextCursor
    if (!more) {
      newest = rows.value[0]
      arrived.value = false
      void catchFocus(heading)
    }
  } catch {
    if (mine === version) fail()
  } finally {
    if (mine === version) {
      busy.value = false
      void notifications.refresh()
    }
  }
}

watch([unread, () => session.status, () => session.user?.accountId], () => {
  version++
  newest = undefined
  busy.value = false
  rows.value = []
  cursor.value = undefined
  arrived.value = false
  if (session.status === 'signedIn') void load()
}, { immediate: true })

// Another tab or device may have read some, and new ones may have arrived. Mark
// those that were read, but only offer the new ones, because someone may be reading.
watch([() => notifications.checked, busy], async ([checked, working], _, onCleanup) => {
  if (!checked || working || failure.value || document.hidden) return
  if (!notifications.count) {
    for (const row of rows.value) row.read = true
    return
  }
  const mine = version
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const query = { maxResults: Math.min(100, rows.value.length + 1) }
    const { data } = await api.GET(path, { params: { query }, signal: controller.signal })
    if (controller.signal.aborted || mine !== version || !data) return
    const read = new Map(data.values.map((row) => [row.id, row.read]))
    for (const row of rows.value) row.read = read.get(row.id) ?? row.read
    // The first row may have left the unread view. Compare with the original
    // boundary, including the fractional seconds in the server's UTC times.
    const before = newest?.created.slice(0, -1)
    arrived.value ||= data.values.some((row) => {
      const time = row.created.slice(0, -1)
      return (!row.read || !unread.value) && (!newest || !before || time > before || (time === before && BigInt(row.id) > BigInt(newest.id)))
    })
  } catch {
    // Check again with the next count.
  }
})

async function mark(entry?: Entry) {
  const first = rows.value[0]
  if (busy.value || !first) return false
  const mine = ++version
  busy.value = true
  try {
    if (entry) {
      const read = !entry.read
      for (const { id } of entry.events) {
        const { response } = await api.PUT(`${path}/{id}`, { params: { path: { id } }, body: { read } })
        if (mine !== version) return false
        if (!response.ok) return fail(response.status)
      }
      for (const row of entry.events) row.read = read
    } else {
      const { response } = await api.POST(`${path}/read`, { body: { through: first.id } })
      if (mine !== version) return false
      if (!response.ok) return fail(response.status)
      for (const row of rows.value) row.read = true
      if (unread.value) cursor.value = undefined
    }
    if (unread.value) rows.value = rows.value.filter((row) => !row.read)
    void catchFocus(heading)
    return true
  } catch {
    if (mine === version) fail()
    return false
  } finally {
    if (mine === version) busy.value = false
    void notifications.refresh()
  }
}

async function open(event: MouseEvent, entry: Entry) {
  if (entry.read) return
  if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || event.button === 1) {
    void mark(entry)
    return
  }
  event.preventDefault()
  await mark(entry) // The link works even if this fails.
  void router.push(destination(entry))
}
</script>

<template>
  <PageHeader :title="t('notification.title')">
    <AppButton :aria-pressed="unread" class="aria-pressed:bg-selected aria-pressed:text-selected-ink aria-pressed:underline" @click="!busy && router.replace({ query: unread ? {} : { unread: 'true' } })">{{ t('notification.only') }}</AppButton>
    <AppButton v-if="rows.length" @click="mark()">{{ t('notification.all') }}</AppButton>
  </PageHeader>
  <div class="max-w-3xl wrap-anywhere">
    <EmptyState v-if="failure" :title="failure === 'missing' ? t('notification.missing') : t('error.title')" :text="failure === 'missing' ? t('issue.notFoundText') : t('error.text')">
      <AppButton @click="load()">{{ t('error.retry') }}</AppButton>
    </EmptyState>
    <template v-else>
      <AppButton v-if="arrived" variant="primary" class="fixed inset-x-4 bottom-4 z-10 mx-auto w-fit" @click="load()">{{ t('notification.new') }}</AppButton>
      <EmptyState v-if="!rows.length && !cursor && !busy && !arrived" :title="unread ? t('notification.caughtUp') : t('notification.empty')" />
      <ol ref="list" class="divide-y divide-hair">
        <li v-for="entry in entries" :key="entry.first.id" class="flex flex-wrap items-center gap-x-4 gap-y-2 py-4">
          <div class="min-w-0 grow basis-80">
            <RouterLink :id="`notification-${entry.first.id}`" :to="destination(entry)" :class="{ 'font-bold': !entry.read }" class="flex min-h-11 flex-wrap items-center gap-x-2 text-accent hover:underline" @click.capture="open($event, entry)" @auxclick.middle="open($event, entry)">
              <template v-if="entry.first.bulkIds">{{ t('bulk.changed', { count: entry.first.bulkIds.length }) }}</template>
              <template v-else>
                <bdi>{{ entry.first.issueKey }}</bdi><bdi>{{ entry.first.summary }}</bdi>
                <SecurityTag :name="entry.first.securityLevel" />
              </template>
            </RouterLink>
            <p v-for="row in entry.events" :key="row.id">
              <bdi v-if="row.bulkIds">{{ row.actor.displayName }}</bdi>
              <i18n-t v-else :keypath="row.kind === 'update' ? `notification.update.${row.event ?? 'updated'}` : `notification.${row.kind}`">
                <template #rule><bdi>{{ row.ruleName }}</bdi></template>
                <template #project><bdi>{{ row.projectKey }}</bdi></template>
                <template #actor><bdi>{{ row.actor.displayName }}</bdi></template>
                <template #from><bdi>{{ name('status', row.fromStatus) }}</bdi></template>
                <template #to><bdi>{{ name('status', row.toStatus) }}</bdi></template>
              </i18n-t>
              <bdi v-if="row.message" class="my-2 block border-s-4 border-rule ps-3 whitespace-pre-wrap wrap-anywhere">{{ row.message }}</bdi>
              <time class="ms-2 text-sm text-muted" :datetime="row.created">{{ formatTime(row.created) }}</time>
            </p>
          </div>
          <AppButton :aria-describedby="`notification-${entry.first.id}`" @click="mark(entry)">{{ entry.read ? t('notification.markUnread') : t('notification.markRead') }}</AppButton>
        </li>
      </ol>
      <LoadingSpinner v-if="busy" />
      <AppButton v-if="cursor" @click="showMore(() => list, () => load(true))">{{ t('activity.more') }}</AppButton>
    </template>
  </div>
</template>
