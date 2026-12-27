<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus } from '../app/focus'
import { pageTitle } from '../app/title'
import GiveDialog from '../search/GiveDialog.vue'
import type { Share } from '../search/share'
import ShareDialog from '../search/ShareDialog.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import ChoiceMenu from '../ui/ChoiceMenu.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import DashboardAbout from './DashboardAbout.vue'
import DashboardDialog from './DashboardDialog.vue'
import DashboardView from './DashboardView.vue'
import { star as changeStar } from './star'

type Dashboard = Schemas['Dashboard']
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const id = computed(() => String(route.params.id))
const dashboard = ref<Dashboard>()
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const home = ref(false)
const notice = ref('')
const message = ref('')
const own = computed(() => dashboard.value?.owner?.accountId === session.user?.accountId)

let latest = 0
async function load() {
  const mine = ++latest
  const path = { id: id.value }
  try {
    const [one, start] = await Promise.all([api.GET('/rest/api/3/dashboard/{id}', { params: { path } }), api.GET('/rest/gidora/1/home')])
    if (mine !== latest) return
    status.value = one.data && start.data ? 'ready' : one.response.status === 404 ? 'missing' : 'failed'
    dashboard.value = one.data
    home.value = start.data?.dashboardId === path.id
    pageTitle.value = one.data?.name ?? ''
  } catch {
    if (mine === latest) status.value = 'failed'
  }
}
watch(id, (now) => {
  latest++
  if (!now || !route.path.startsWith('/dashboards/')) return
  status.value = 'loading'
  notice.value = message.value = ''
  void load()
}, { immediate: true })

type Action = 'edit' | 'share' | 'give' | 'copy' | 'home' | 'delete'
const options = computed(() => ([
  ['edit', 'dashboard.edit', own.value], ['share', 'filter.share', own.value], ['give', 'filter.give', own.value], ['copy', 'dashboard.copy', true],
  ['home', home.value ? 'dashboard.unsetHome' : 'dashboard.setHome', true], ['delete', 'dashboard.delete', own.value],
] as [Action, string, boolean][]).flatMap(([value, label, there]) => there ? [{ value, label: t(label) }] : []))

const mode = ref<'edit' | 'copy'>('edit')
const naming = ref(false)
const sharing = ref(false)
const giving = ref(false)
const asking = ref(false)
function act(action: Action) {
  notice.value = message.value = ''
  switch (action) {
    case 'share': sharing.value = true; break
    case 'give': giving.value = true; break
    case 'delete': asking.value = true; break
    case 'home': void run(changeHome); break
    default:
      mode.value = action
      naming.value = true
  }
}

let busy = false
async function run(change: (id: string) => Promise<void>) {
  if (busy) return
  busy = true
  notice.value = message.value = ''
  const wanted = id.value
  try {
    await change(wanted)
  } catch {
    if (wanted === id.value) message.value = t('issue.saveFailed')
  } finally {
    busy = false
  }
}
async function changeHome(id: string) {
  const params = { path: { id } }
  const on = !home.value
  const { response } = on ? await api.PUT('/rest/gidora/1/dashboard/{id}/home', { params }) : await api.DELETE('/rest/gidora/1/dashboard/{id}/home', { params })
  if (!response.ok) throw new Error()
  if (id !== dashboard.value?.id) return
  home.value = on
  notice.value = t(on ? 'dashboard.homeSet' : 'dashboard.homeUnset')
}
const star = () => run(async (id) => {
  const isFavourite = await changeStar(dashboard.value!)
  if (id === dashboard.value?.id) dashboard.value = { ...dashboard.value, isFavourite }
})
const remove = () => run(async (id) => {
  const { response } = await api.DELETE('/rest/api/3/dashboard/{id}', { params: { path: { id } } })
  // 404: it was deleted on another page, which is just as good.
  if (!response.ok && response.status !== 404) throw new Error()
  asking.value = false
  await router.push('/dashboards')
})
function saved(d: Dashboard) {
  if (mode.value === 'copy') return void router.push(`/dashboards/${d.id}`)
  dashboard.value = d
  pageTitle.value = d.name ?? ''
}
function shared(id: string, sharePermissions: Share[]) {
  if (dashboard.value?.id === id) dashboard.value = { ...dashboard.value, sharePermissions }
}
// The new owner may not share it with the present one.
async function given() {
  await load()
  void catchFocus(() => document.querySelector('main h1'))
}
</script>

<template>
  <PageHeader :title="dashboard?.name ?? t('dashboard.one')" :plain="!!dashboard">
    <template v-if="status === 'ready' && dashboard">
      <AppButton @click="star">{{ t(dashboard.isFavourite ? 'filter.unstar' : 'filter.star') }}</AppButton>
      <ChoiceMenu icon="more" :label="t('dashboard.actions')" :options="options" @choose="act" />
    </template>
  </PageHeader>
  <LoadingSpinner v-if="status === 'loading'" />
  <EmptyState v-else-if="status === 'missing'" :title="t('dashboard.notFound')" :text="t('dashboard.notFoundText')">
    <RouterLink to="/dashboards" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('nav.dashboards') }}</RouterLink>
  </EmptyState>
  <EmptyState v-else-if="status === 'failed' || !dashboard" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <template v-else>
    <div class="mb-4 wrap-anywhere">
      <p v-if="dashboard.description" class="mb-2 max-w-prose whitespace-pre-wrap"><bdi>{{ dashboard.description }}</bdi></p>
      <DashboardAbout :dashboard="dashboard" />
      <p role="status" class="font-bold">{{ notice }}</p>
      <p role="alert" class="font-bold text-accent">{{ asking ? '' : message }}</p>
    </div>
    <DashboardView :id="Number(dashboard.id)" :key="dashboard.id" :own="own" />
  </template>
  <DashboardDialog v-model:open="naming" :mode="mode" :dashboard="dashboard" @saved="saved" />
  <ShareDialog v-model:open="sharing" dashboard :item="dashboard" @changed="shared" />
  <GiveDialog v-model:open="giving" dashboard :item="dashboard" @given="given" />
  <AppDialog v-model:open="asking" :title="t('dashboard.deleteTitle')">
    <p class="mb-3 font-bold wrap-anywhere"><bdi>{{ dashboard?.name }}</bdi></p>
    <p>{{ t('dashboard.deleteText') }}</p>
    <p v-if="dashboard?.sharePermissions?.length" class="mt-3">{{ t('dashboard.deleteShared') }}</p>
    <p role="alert" class="font-bold text-accent">{{ message }}</p>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="danger" @click="remove">{{ t('dashboard.delete') }}</AppButton>
    </template>
  </AppDialog>
</template>
