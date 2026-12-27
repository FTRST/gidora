<script setup lang="ts">
import { collator } from '../i18n'
import { computed, onMounted, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import TextInput from '../ui/TextInput.vue'
import { isolate } from '../permissions/schemes'
import { useSessionStore } from '../stores/session'
import ShareDialog from './ShareDialog.vue'
import type { Share } from './share'

const props = defineProps<{ current?: Schemas['Filter']; jql: string; valid: boolean; columns?: string[]; rearranged: boolean }>()
const savedColumns = defineModel<string[]>('saved')
const filters = defineModel<Schemas['Filter'][]>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const isOwn = (f?: Schemas['Filter']) => f?.owner?.accountId === session.user?.accountId
const own = computed(() => isOwn(props.current))
// The filter in the address can be someone else's without a star. It isn't one of the saved ones.
const list = computed(() => (filters.value ?? []).filter((f) => isOwn(f) || f.favourite).sort((a, b) =>
  Number(!!b.favourite) - Number(!!a.favourite) || collator.value.compare(a.name, b.name)))
const expanded = ref(false)
const open = ref(false)
const sharing = ref(false)
const mode = ref<'create' | 'rename' | 'delete'>('create')
const name = ref('')
const initial = ref('')
const star = ref(false)
const busy = ref(false)
const failed = ref(false)
const message = ref('')
const nameError = ref('')
const changed = computed(() => props.current && (props.current.jql !== props.jql || props.rearranged))
const title = computed(() => t(mode.value === 'delete' ? 'filter.confirm' : mode.value === 'rename' ? 'filter.rename' : 'filter.save'))

async function load() {
  failed.value = false
  try {
    const { data } = await api.GET('/rest/api/3/filter/my', { params: { query: { includeFavourites: true } } })
    if (!data) throw new Error()
    filters.value = data
  } catch {
    failed.value = true
  }
}
onMounted(load)

// Buttons and links here often go away when they're used. The first one stays.
const bar = useTemplateRef<HTMLElement>('bar')
const stay = () => catchFocus(() => bar.value?.querySelector('button'))
watch(expanded, stay)
async function retry() {
  await load()
  void stay()
}
// Back must not retarget an open rename, delete or share dialog to another filter.
onBeforeRouteUpdate(() => !open.value && !sharing.value)

function edit(action: typeof mode.value) {
  if (busy.value) return
  mode.value = action
  initial.value = name.value = action === 'rename' ? props.current!.name : ''
  star.value = false
  nameError.value = message.value = ''
  open.value = true
}

function shared(id: string, sharePermissions: Share[]) {
  filters.value = filters.value?.map((f) => (f.id === id ? { ...f, sharePermissions } : f))
}

async function saveColumns(id: string, columns: string[]) {
  try {
    const { response } = await api.PUT('/rest/api/3/filter/{id}/columns', { params: { path: { id: Number(id) } }, body: { columns } })
    return response.ok
  } catch {
    return false
  }
}

async function save(action: typeof mode.value | 'star' | 'update') {
  if (busy.value) return
  nameError.value = message.value = ''
  if (action === 'rename' || action === 'create') {
    if (!name.value.trim() || [...name.value.trim()].length > 255) {
      nameError.value = t('filter.invalid')
      return focusError('#save-filter')
    }
  }
  const address = route.fullPath
  const current = props.current
  const params = { path: { id: Number(current?.id) } }
  const { jql, columns } = props
  // Only what was chosen. The default can change with the query.
  const change = action === 'create' || (action === 'update' && props.rearranged) ? columns : undefined
  busy.value = true
  try {
    if (action === 'delete') {
      const result = await api.DELETE('/rest/api/3/filter/{id}', { params })
      if (!result.response.ok) throw new Error()
      open.value = false
      filters.value = filters.value?.filter((f) => f.id !== current?.id)
      if (address === route.fullPath) await router.replace({ path: '/search', query: { jql, columns: columns?.join() } })
      return
    }
    const result = action === 'create'
      ? await api.POST('/rest/api/3/filter', { body: { name: name.value, favourite: star.value, jql, sharePermissions: [] } })
      : action === 'star'
        ? current?.favourite
          ? await api.DELETE('/rest/api/3/filter/{id}/favourite', { params })
          : await api.PUT('/rest/api/3/filter/{id}/favourite', { params })
        : await api.PUT('/rest/api/3/filter/{id}', { params, body: action === 'rename' ? { name: name.value } : { name: current!.name, jql } })
    if (!result.data) {
      const fields = (result.error as Schemas['ErrorCollection'] | undefined)?.errors
      if (fields?.name && open.value) nameError.value = t('filter.duplicate')
      else message.value = t(fields?.filter ? 'filter.limit' : 'issue.saveFailed')
      return
    }
    const saved = result.data
    filters.value = [...filters.value!.filter((f) => f.id !== saved.id), saved]
    const lost = !!change && !await saveColumns(saved.id!, change)
    if (lost) message.value = t('filter.columnsFailed')
    open.value = false
    if (change && !lost && (address === route.fullPath || route.query.filter === saved.id)) savedColumns.value = change
    if (address === route.fullPath && (action === 'create' || action === 'update')) {
      await router.push({ query: { filter: saved.id, columns: lost ? change.join() : undefined } })
    }
  } catch {
    message.value = t('issue.saveFailed')
  } finally {
    busy.value = false
    void (nameError.value ? focusError('#save-filter') : stay())
  }
}
</script>

<template>
  <div ref="bar" class="mb-4 border-b border-hair pb-3 [overflow-wrap:anywhere]">
    <p v-if="failed" role="alert">{{ t('filter.failed') }} <AppButton @click="retry">{{ t('error.retry') }}</AppButton></p>
    <LoadingSpinner v-else-if="!filters" />
    <div v-else class="flex flex-wrap items-center gap-2">
      <AppButton :aria-expanded="expanded" @click="expanded = !expanded">{{ t('filter.list') }} ({{ list.length }})</AppButton>
      <template v-if="current">
        <strong class="min-w-0"><bdi>{{ current.name }}</bdi></strong>
        <AppButton @click="save('star')">{{ t(current.favourite ? 'filter.unstar' : 'filter.star') }}</AppButton>
        <template v-if="own">
          <AppButton aria-haspopup="dialog" @click="sharing = true">{{ t('filter.share') }}</AppButton>
          <AppButton @click="edit('rename')">{{ t('filter.rename') }}</AppButton>
          <AppButton @click="edit('delete')">{{ t('action.delete') }}</AppButton>
        </template>
        <AppButton v-if="own && changed" :disabled="!valid" variant="primary" @click="save('update')">{{ t('filter.update') }}</AppButton>
      </template>
      <AppButton v-if="changed || !route.query.filter || current && !own" :disabled="!valid" @click="edit('create')">{{ t(current ? 'filter.copy' : 'action.save') }}</AppButton>
      <RouterLink v-if="current" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/filters/${current.id}/report`">{{ t('progress.createdAndFinished') }}</RouterLink>
    </div>
    <p v-if="filters && current && !own" class="mt-2 text-sm text-muted">{{ t('filter.owner', { name: isolate(current.owner?.displayName) }) }}</p>
    <p v-if="!open && message" role="alert">{{ message }}</p>
    <ul v-if="expanded" class="mt-2 max-h-64 overflow-y-auto">
      <li v-for="f in list" :key="f.id">
        <RouterLink class="flex min-h-11 items-center gap-2 px-1 font-bold text-accent underline focus-visible:-outline-offset-3" :to="{ query: { filter: f.id } }" :aria-current-value="f.id === current?.id ? 'page' : 'false'" @click="expanded = false">
          <span v-if="f.favourite" :aria-label="t('filter.starred')" role="img">★</span><bdi>{{ f.name }}</bdi>
        </RouterLink>
      </li>
      <li v-if="!list.length">{{ t('filter.empty') }}</li>
    </ul>
  </div>
  <ShareDialog v-model:open="sharing" :item="current" @changed="shared" />
  <AppDialog v-model:open="open" :title="title" :dirty="name !== initial || star">
    <p v-if="mode === 'delete'"><bdi class="[overflow-wrap:anywhere]">{{ current?.name }}</bdi></p>
    <p v-if="mode === 'delete' && current?.sharePermissions?.length" class="mt-3">{{ t('filter.deleteShared') }}</p>
    <form v-if="mode !== 'delete'" id="save-filter" @submit.prevent="save(mode)">
      <FormField :label="t('filter.name')" :error="nameError"><TextInput v-model="name" dir="auto" /></FormField>
      <AppButton v-if="mode === 'create'" :aria-pressed="star" @click="star = !star">
        <span aria-hidden="true">{{ star ? '★' : '☆' }}</span>{{ t('filter.star') }}
      </AppButton>
    </form>
    <p v-if="message" role="alert">{{ message }}</p>
    <template #footer="{ close }">
      <AppButton :disabled="busy" @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="mode === 'delete'" variant="danger" @click="save('delete')">{{ t('action.delete') }}</AppButton>
      <AppButton v-else form="save-filter" type="submit" variant="primary">{{ t('action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
