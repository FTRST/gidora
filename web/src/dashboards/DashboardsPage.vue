<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, showMore } from '../app/focus'
import GiveDialog from '../search/GiveDialog.vue'
import type { Share } from '../search/share'
import ShareDialog from '../search/ShareDialog.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import DashboardAbout from './DashboardAbout.vue'
import DashboardDialog from './DashboardDialog.vue'
import { star as changeStar } from './star'

type Dashboard = Schemas['Dashboard']
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()

// What to look for is in the address, so a link shows the same list.
const query = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const views = computed(() => [
  { value: '', label: t('dashboard.all') }, { value: 'mine', label: t('dashboard.own') },
  { value: 'starred', label: t('filter.starred') }, { value: 'shared', label: t('dashboard.sharedWithMe') },
  ...(session.administrator ? [{ value: 'every', label: t('dashboard.every') }] : []),
])
const view = computed({
  get: () => views.value.find((v) => v.value === route.query.show)?.value ?? '',
  set: (show) => { void router.replace({ query: { ...route.query, show: show || undefined } }) },
})
const typed = ref(query.value)
let timer: ReturnType<typeof setTimeout> | undefined
watch(typed, (text) => {
  clearTimeout(timer)
  if (text.trim() !== query.value) timer = setTimeout(() => router.replace({ query: { ...route.query, q: text.trim() || undefined } }), 250)
})
onBeforeUnmount(() => clearTimeout(timer))

const own = (d: Dashboard) => d.owner?.accountId === session.user?.accountId
// Administrators also get dashboards that they can't open. Those have no description.
const opens = (d: Dashboard) => d.description !== undefined

const found = ref<Dashboard[]>()
const more = ref(false)
const failed = ref(false)
const message = ref('')
const list = useTemplateRef<HTMLElement>('list')
let next = 0
let latest = 0
async function load(add = false) {
  const mine = ++latest
  const show = view.value
  failed.value = false
  if (!add) {
    found.value = undefined
    next = 0
  }
  const added: Dashboard[] = []
  let last = false
  try {
    // The server has no list without my own, so a whole page can be mine.
    while (!last && !added.length) {
      const { data } = await api.GET('/rest/api/3/dashboard/search', { params: { query: {
        dashboardName: query.value || undefined, accountId: show === 'mine' ? session.user?.accountId : undefined,
        orderBy: show === 'starred' ? '-is_favorite' : 'name', overrideSharePermissions: show === 'every' || undefined, startAt: next, maxResults: 50,
      } } })
      if (mine !== latest) return
      if (!data?.values) throw new Error()
      const page = data.values
      added.push(...page.filter((d) => show === 'starred' ? d.isFavourite : show === 'shared' ? !own(d) : true))
      next += page.length
      last = !!data.isLast || !page.length || (show === 'starred' && page.some((d) => !d.isFavourite))
    }
  } catch {
    if (mine === latest) failed.value = true
    return
  }
  found.value = [...(found.value ?? []), ...added]
  more.value = !last
}
watch([query, view], ([text]) => {
  if (text !== typed.value.trim()) typed.value = text // Back and Forward
  void load()
}, { immediate: true })

let busy = false
async function star(d: Dashboard) {
  if (busy) return
  busy = true
  message.value = ''
  try {
    const isFavourite = await changeStar(d)
    found.value = found.value?.map((x) => (x.id === d.id ? { ...x, isFavourite } : x))
  } catch {
    message.value = t('issue.saveFailed')
  } finally {
    busy = false
  }
}

const chosen = ref<Dashboard>()
const creating = ref(false)
const sharing = ref(false)
const giving = ref(false)
function share(d: Dashboard) {
  chosen.value = d
  sharing.value = true
}
function give(d: Dashboard) {
  chosen.value = d
  giving.value = true
}
const shared = (id: string, sharePermissions: Share[]) => {
  found.value = found.value?.map((x) => (x.id === id ? { ...x, sharePermissions } : x))
}
async function given() {
  await load()
  void catchFocus(() => document.querySelector('main h1'))
}
</script>

<template>
  <PageHeader :title="t('nav.dashboards')"><AppButton variant="primary" @click="creating = true">{{ t('dashboard.create') }}</AppButton></PageHeader>
  <div class="max-w-3xl">
    <p class="mb-4 max-w-prose">{{ t('dashboard.about') }}</p>
    <FormRow>
      <FormField :label="t('dashboard.find')"><TextInput v-model="typed" type="search" dir="auto" autocomplete="off" /></FormField>
      <FormField :label="t('dashboard.show')" :hint="view === 'every' ? t('dashboard.everyHint') : undefined"><SelectInput v-model="view" :options="views" /></FormField>
    </FormRow>
    <p role="alert" class="text-accent">{{ message }}</p>
    <ul v-if="found?.length" ref="list" class="border-t border-hair">
      <li v-for="d in found" :key="d.id" class="flex flex-wrap items-center gap-2 border-b border-hair py-3 wrap-anywhere">
        <div class="min-w-0 grow basis-64">
          <RouterLink v-if="opens(d)" :id="`dashboard-${d.id}`" :to="`/dashboards/${d.id}`" class="inline-flex min-h-11 items-center font-bold text-accent underline"><bdi class="min-w-0">{{ d.name }}</bdi></RouterLink>
          <p v-else :id="`dashboard-${d.id}`" class="font-bold"><bdi>{{ d.name }}</bdi></p>
          <p v-if="d.description" class="line-clamp-3 whitespace-pre-wrap"><bdi>{{ d.description }}</bdi></p>
          <DashboardAbout :dashboard="d" />
        </div>
        <AppButton v-if="opens(d)" :aria-describedby="`dashboard-${d.id}`" @click="star(d)">{{ t(d.isFavourite ? 'filter.unstar' : 'filter.star') }}</AppButton>
        <AppButton v-if="own(d)" :aria-describedby="`dashboard-${d.id}`" @click="share(d)">{{ t('filter.share') }}</AppButton>
        <AppButton v-if="own(d) || view === 'every'" :aria-describedby="`dashboard-${d.id}`" @click="give(d)">{{ t('filter.give') }}</AppButton>
      </li>
    </ul>
    <EmptyState v-if="failed" class="mt-4" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load(!!found)">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!found" />
    <EmptyState v-else-if="!found.length" :title="t('dashboard.none')" :text="query || view ? undefined : t('dashboard.noneText')" />
    <AppButton v-else-if="more" class="mt-4" @click="showMore(() => list, () => load(true))">{{ t('search.more') }}</AppButton>
  </div>
  <DashboardDialog v-model:open="creating" mode="create" @saved="router.push(`/dashboards/${$event.id}`)" />
  <ShareDialog v-model:open="sharing" dashboard :item="chosen" @changed="shared" />
  <GiveDialog v-model:open="giving" dashboard :item="chosen" @given="given" />
</template>
