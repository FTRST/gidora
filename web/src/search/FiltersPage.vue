<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, showMore } from '../app/focus'
import { isolate } from '../permissions/schemes'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'
import GiveDialog from './GiveDialog.vue'
import { useShareName, type Share } from './share'
import ShareDialog from './ShareDialog.vue'

type Filter = Schemas['FilterDetails']
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const shareName = useShareName()

// What to look for is in the address, so a link shows the same list.
const query = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''))
const all = computed({
  get: () => session.administrator && route.query.all === 'true',
  set: (on) => { void router.replace({ query: { ...route.query, all: on ? 'true' : undefined } }) },
})
const typed = ref(query.value)
let timer: ReturnType<typeof setTimeout> | undefined
watch(typed, (text) => {
  clearTimeout(timer)
  if (text.trim() !== query.value) timer = setTimeout(() => router.replace({ query: { ...route.query, q: text.trim() || undefined } }), 250)
})
onBeforeUnmount(() => clearTimeout(timer))

const found = ref<Filter[]>()
const total = ref(0)
const failed = ref(false)
const message = ref('')
const list = useTemplateRef<HTMLElement>('list')
let latest = 0
async function load(more = false) {
  const mine = ++latest
  failed.value = false
  if (!more) found.value = undefined
  let page
  try {
    page = (await api.GET('/rest/api/3/filter/search', { params: { query: {
      filterName: query.value || undefined, isSubstringMatch: true, overrideSharePermissions: all.value || undefined,
      startAt: found.value?.length ?? 0, maxResults: 50,
    } } })).data
  } catch {
    // Handled below, like an answer without data.
  }
  if (mine !== latest) return
  failed.value = !page?.values
  if (!page?.values) return
  found.value = [...(found.value ?? []), ...page.values]
  total.value = page.total ?? 0
}
watch([query, all], ([text]) => {
  if (text !== typed.value.trim()) typed.value = text // Back and Forward
  void load()
}, { immediate: true })

const own = (f: Filter) => f.owner?.accountId === session.user?.accountId
// Administrators also get filters that they can't open. Those have no description.
const opens = (f: Filter) => f.description !== undefined

let busy = false
async function star(f: Filter) {
  if (busy) return
  busy = true
  message.value = ''
  const params = { path: { id: Number(f.id) } }
  try {
    const { data } = f.favourite ? await api.DELETE('/rest/api/3/filter/{id}/favourite', { params }) : await api.PUT('/rest/api/3/filter/{id}/favourite', { params })
    if (!data) throw new Error()
    found.value = found.value?.map((x) => (x.id === f.id ? { ...x, favourite: data.favourite } : x))
  } catch {
    message.value = t('issue.saveFailed')
  } finally {
    busy = false
  }
}

const chosen = ref<Filter>()
const sharing = ref(false)
const giving = ref(false)
function share(f: Filter) {
  chosen.value = f
  sharing.value = true
}
function give(f: Filter) {
  chosen.value = f
  giving.value = true
}
function shared(id: string, shares: Share[]) {
  const f = found.value?.find((x) => x.id === id)
  if (f) f.sharePermissions = shares
}
async function given() {
  await load()
  void catchFocus(() => document.querySelector('main h1'))
}
</script>

<template>
  <PageHeader :title="t('filter.title')">
    <RouterLink to="/search" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('nav.search') }}</RouterLink>
  </PageHeader>
  <div class="max-w-3xl">
    <p class="mb-4 max-w-prose">{{ t('filter.about') }}</p>
    <FormField :label="t('filter.find')"><TextInput v-model="typed" type="search" dir="auto" autocomplete="off" /></FormField>
    <CheckBox v-if="session.administrator" v-model="all" class="mb-3" :label="t('filter.all')" :hint="t('filter.allHint')" />
    <p role="alert" class="text-accent">{{ message }}</p>
    <ul v-if="found?.length" ref="list" class="border-t border-hair">
      <li v-for="f in found" :key="f.id" class="flex flex-wrap items-center gap-2 border-b border-hair py-3 wrap-anywhere">
        <div class="min-w-0 grow basis-64">
          <RouterLink v-if="opens(f)" :id="`filter-${f.id}`" :to="`/search?filter=${f.id}`" class="inline-flex min-h-11 items-center font-bold text-accent underline"><bdi class="min-w-0">{{ f.name }}</bdi></RouterLink>
          <p v-else :id="`filter-${f.id}`" class="font-bold"><bdi>{{ f.name }}</bdi></p>
          <p v-if="f.description" dir="auto">{{ f.description }}</p>
          <p class="text-sm text-muted">
            {{ own(f) ? t('filter.mine') : t('filter.owner', { name: isolate(f.owner?.displayName) }) }}<template v-if="f.owner?.active === false"> · {{ t('people.inactive') }}</template>
          </p>
          <p class="text-sm text-muted">{{ f.sharePermissions?.length ? t('filter.sharedList', { list: f.sharePermissions.map(shareName).join(' · ') }) : t('filter.private') }}</p>
        </div>
        <AppButton v-if="opens(f)" :aria-describedby="`filter-${f.id}`" @click="star(f)">{{ t(f.favourite ? 'filter.unstar' : 'filter.star') }}</AppButton>
        <AppButton v-if="own(f)" :aria-describedby="`filter-${f.id}`" @click="share(f)">{{ t('filter.share') }}</AppButton>
        <AppButton v-if="own(f) || all" :aria-describedby="`filter-${f.id}`" @click="give(f)">{{ t('filter.give') }}</AppButton>
      </li>
    </ul>
    <EmptyState v-if="failed" class="mt-4" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load(!!found)">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!found" />
    <EmptyState v-else-if="!found.length" :title="t('filter.none')" :text="query ? undefined : t('filter.empty')" />
    <AppButton v-else-if="found.length < total" class="mt-4" @click="showMore(() => list, () => load(true))">{{ t('search.more') }}</AppButton>
  </div>
  <ShareDialog v-model:open="sharing" :filter="chosen" @changed="shared" />
  <GiveDialog v-model:open="giving" :filter="chosen" @given="given" />
</template>
