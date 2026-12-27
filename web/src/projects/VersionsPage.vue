<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus, focusError } from '../app/focus'
import { all } from '../fields/fields'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { usePermissions } from './permissions'

type Version = Schemas['Version']
const { t, n } = useI18n()
const { formatDate } = useDates()
const route = useRoute()
const router = useRouter()
const project = computed(() => String(route.params.key))
const { can, failed: permissionsFailed, missing: gone, pending, loadPermissions } = usePermissions('projectKey', () => project.value)
const manage = computed(() => can('ADMINISTER_PROJECTS'))
const items = ref<Version[]>()
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')

const stateOf = (v: Version) => v.archived ? 'archived' : v.released ? 'released' : 'unreleased'
const lists = computed(() => [
  { value: 'unreleased', label: t('version.unreleased') },
  { value: 'released', label: t('version.released') },
  { value: 'archived', label: t('version.archived') },
  { value: 'all', label: t('version.all') },
])
const list = computed(() => lists.value.find((l) => l.value === route.query.status)?.value ?? 'unreleased')
const shown = computed(() => items.value?.filter((v) => list.value === 'all' || stateOf(v) === list.value) ?? [])
const choose = (value: string) => router.replace({ query: value === 'unreleased' ? {} : { status: value } })

const pad = (value: number) => String(value).padStart(2, '0')
/** The day here, which can be another one than in UTC. */
function today() {
  const now = new Date()
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
}
const overdue = (v: Version) => stateOf(v) === 'unreleased' && !!v.releaseDate && v.releaseDate < today()
function progress(v: Version) {
  const { done = 0, inProgress = 0, toDo = 0, unmapped = 0 } = v.issuesStatusForFixVersion ?? {}
  return { done, inProgress, toDo: toDo + unmapped, total: done + inProgress + toDo + unmapped }
}

const empty = { name: '', description: '', start: '', release: '', next: '' }
type Draft = typeof empty
type Dialog = 'save' | 'release' | 'delete'
const open = ref(false)
const action = ref<Dialog>('save')
const chosen = ref<Version>()
const draft = ref<Draft>({ ...empty })
const before = ref<Draft>({ ...empty })
const errors = ref<Partial<Draft>>({})
const error = ref('')
/** Where a button without a dialog failed. */
const failedItem = ref<string>()
const said = ref('')
const uses = ref<Schemas['VersionIssueCounts']>()
const titles = computed(() => ({ save: chosen.value ? 'version.edit' : 'version.add', release: 'version.releaseTitle', delete: 'version.delete' }))
const dirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(before.value))
/** The versions that issues can get in place of the chosen one. */
const others = computed(() => items.value?.filter((v) => v.id !== chosen.value?.id && (action.value === 'release' ? stateOf(v) === 'unreleased' : !v.archived)) ?? [])
const targets = computed(() => [{ value: '', label: t(action.value === 'release' ? 'version.stay' : 'version.noReplacement') }, ...others.value.map((v) => ({ value: v.id!, label: v.name! }))])
const unfinished = computed(() => {
  const { total, done } = progress(chosen.value ?? {})
  return total - done
})
let busy = false

async function load() {
  const wanted = project.value
  try {
    const found = await all<Version>((startAt) => api.GET('/rest/api/3/project/{projectIdOrKey}/version', {
      params: { path: { projectIdOrKey: wanted }, query: { startAt, maxResults: 100, expand: 'issuesstatus' } },
    }))
    if (wanted !== project.value) return
    items.value = found
    status.value = 'ready'
  } catch (problem) {
    if (wanted === project.value) status.value = problem instanceof Response && problem.status === 404 ? 'missing' : 'failed'
  }
}
function reload() {
  status.value = 'loading'
  void load()
}
watch(project, () => {
  open.value = false
  said.value = ''
  reload()
}, { immediate: true })

async function loadUses(item: Version) {
  try {
    const { data } = await api.GET('/rest/api/3/version/{id}/relatedIssueCounts', { params: { path: { id: item.id! } } })
    if (chosen.value === item) uses.value = data
  } catch {
    // The dialog says what happens without the numbers too.
  }
}
function start(what: Dialog, item?: Version) {
  if (busy) return
  action.value = what
  chosen.value = item
  draft.value = {
    name: item?.name ?? '', description: item?.description ?? '', start: item?.startDate ?? '',
    release: item?.releaseDate ?? (what === 'release' ? today() : ''), next: '',
  }
  before.value = { ...draft.value }
  error.value = said.value = ''
  failedItem.value = undefined
  errors.value = {}
  uses.value = undefined
  open.value = true
  if (what === 'delete') void loadUses(item!)
}

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()
function check(): Partial<Draft> {
  if (action.value === 'delete') return {}
  const { name, description, start, release } = draft.value
  const text = name.trim()
  return {
    ...((!text || [...text].length > 255) && { name: t('component.nameWrong') }),
    ...(items.value?.some((v) => v.id !== chosen.value?.id && same(v.name ?? '', text)) && { name: t('version.nameTaken') }),
    ...(new TextEncoder().encode(description).length > 16384 && { description: t('version.tooLong') }),
    ...(start && release && start > release && { release: t('version.dates') }),
  }
}

const path = '/rest/api/3/version/{id}'
const update = (item: Version, body: Version) => api.PUT(path, { params: { path: { id: item.id! } }, body })
function send() {
  const item = chosen.value
  const { name, description, start, release, next } = draft.value
  const target = others.value.find((v) => v.id === next)
  if (action.value === 'delete') {
    const id = target && Number(target.id)
    return api.POST('/rest/api/3/version/{id}/removeAndSwap', { params: { path: { id: item!.id! } }, body: { ...(id && { moveFixIssuesTo: id, moveAffectedIssuesTo: id }) } })
  }
  if (action.value === 'release') return update(item!, { released: true, releaseDate: release, ...(target && { moveUnfixedIssuesTo: target.self }) })
  const body = { name: name.trim(), description, startDate: start, releaseDate: release }
  return item ? update(item, body) : api.POST('/rest/api/3/version', { body: { ...body, project: project.value } })
}
const back = (id?: string) => document.getElementById('version-' + id) ?? document.querySelector<HTMLElement>('main h1')

async function submit() {
  if (busy) return
  error.value = ''
  errors.value = check()
  if (Object.keys(errors.value).length) return focusError('#version-form')
  busy = true
  try {
    const { response, error: problem } = await send()
    if (response.ok) {
      await load()
      open.value = false
      void catchFocus(() => back(chosen.value?.id))
      return
    }
    const refused = (problem as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    if (refused.name && action.value === 'save') errors.value.name = t('version.nameTaken')
    if (refused.releaseDate || refused.startDate) errors.value.release = t('version.dates')
    if (Object.keys(errors.value).length) void focusError('#version-form')
    else error.value = response.status === 404 || Object.keys(refused).length ? 'version.changed' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}

/** A change without a dialog. */
async function change(item: Version, request: () => Promise<{ response: Response }>, done?: () => void) {
  if (busy) return
  busy = true
  error.value = said.value = ''
  failedItem.value = item.id
  const button = document.activeElement
  try {
    const { response } = await request()
    if (!response.ok) {
      error.value = response.status === 404 ? 'version.changed' : 'issue.saveFailed'
      return
    }
    await load()
    await nextTick()
    done?.()
    // Moving a button on the page takes its focus away.
    if (button instanceof HTMLElement && button.isConnected && document.activeElement !== button) button.focus()
    void catchFocus(() => back(item.id))
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
/** Changes places with the next one of this list, whatever is between them. */
function move(at: number, step: 1 | -1) {
  const item = shown.value[at]!, other = shown.value[at + step]!
  const [first, second] = step < 0 ? [item, other] : [other, item]
  void change(item, () => api.POST('/rest/api/3/version/{id}/move', { params: { path: { id: second.id! } }, body: { after: first.self } }),
    () => (said.value = t('version.moved', { name: item.name, position: n(shown.value.findIndex((v) => v.id === item.id) + 1) })))
}

const search = (id?: string) => ({ path: '/search', query: { jql: `fixVersion = ${id}` } })
</script>

<template>
  <PageHeader :title="t('version.title')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/projects/${project}`">{{ t('issue.project') }}</RouterLink>
    <AppButton v-if="manage && status === 'ready'" @click="start('save')">{{ t('version.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="status === 'missing' || gone" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <EmptyState v-else-if="status === 'failed' || permissionsFailed" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="reload(); loadPermissions()">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <LoadingSpinner v-else-if="pending || status === 'loading'" />
  <EmptyState v-else-if="!items?.length" :title="t('version.none')" :text="t(manage ? 'version.about' : 'version.noneText')" />
  <section v-else class="max-w-3xl wrap-anywhere">
    <p class="max-w-prose">{{ t('version.about') }}</p>
    <p class="mb-4 max-w-prose">{{ t('version.visible') }}</p>
    <FormField :label="t('version.list')"><SelectInput :model-value="list" :options="lists" @update:model-value="choose" /></FormField>
    <p role="status" class="sr-only">{{ said }}</p>
    <EmptyState v-if="!shown.length" :title="t('version.noneHere')" :text="t('version.noneHereText')" />
    <ul v-else>
      <li v-for="(item, i) in shown" :key="item.id" class="border-t border-hair py-4">
        <h2 :id="'version-' + item.id" tabindex="-1" dir="auto" class="text-lg tracking-normal normal-case">{{ item.name }}</h2>
        <p v-if="item.description" dir="auto" class="whitespace-pre-line">{{ item.description }}</p>
        <p v-if="item.archived" class="text-sm">{{ t('version.isArchived') }}</p>
        <p v-else-if="item.released && list === 'all'" class="text-sm">{{ t('version.isReleased') }}</p>
        <dl v-if="item.startDate || item.releaseDate" class="mt-1 text-sm">
          <div v-if="item.startDate" class="flex flex-wrap gap-x-2"><dt class="text-muted">{{ t('sprint.starts') }}</dt><dd>{{ formatDate(item.startDate) }}</dd></div>
          <div v-if="item.releaseDate" class="flex flex-wrap gap-x-2"><dt class="text-muted">{{ t('version.releaseDate') }}</dt><dd>{{ formatDate(item.releaseDate) }}</dd></div>
        </dl>
        <p v-if="overdue(item)" class="mt-1 text-sm font-bold">{{ t('version.overdue') }}</p>
        <!-- The numbers below say the same. -->
        <div v-if="progress(item).total" aria-hidden="true" class="mt-3 flex h-3 overflow-hidden rounded border border-rule">
          <div class="bg-ink" :style="{ flexGrow: progress(item).done }" />
          <div class="bg-muted" :style="{ flexGrow: progress(item).inProgress }" />
          <div class="bg-bg" :style="{ flexGrow: progress(item).toDo }" />
        </div>
        <p class="mt-1 text-sm">{{ t('version.counts', { finished: n(progress(item).done), progress: n(progress(item).inProgress), todo: n(progress(item).toDo) }) }}</p>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <RouterLink class="inline-flex min-h-11 items-center pe-2 font-bold text-accent underline" :aria-describedby="'version-' + item.id" :to="search(item.id)">{{ t('component.issues', { count: n(progress(item).total) }) }}</RouterLink>
          <template v-if="manage">
            <template v-if="!item.archived">
              <AppButton v-if="item.released" :aria-describedby="'version-' + item.id" @click="change(item, () => update(item, { released: false }))">{{ t('version.unrelease') }}</AppButton>
              <AppButton v-else :aria-describedby="'version-' + item.id" @click="start('release', item)">{{ t('version.release') }}</AppButton>
            </template>
            <AppButton :aria-describedby="'version-' + item.id" @click="start('save', item)">{{ t('version.edit') }}</AppButton>
            <AppButton v-if="i" :aria-describedby="'version-' + item.id" @click="move(i, -1)">{{ t('fields.up') }}</AppButton>
            <AppButton v-if="i < shown.length - 1" :aria-describedby="'version-' + item.id" @click="move(i, 1)">{{ t('fields.down') }}</AppButton>
            <AppButton :aria-describedby="'version-' + item.id" @click="change(item, () => update(item, { archived: !item.archived }))">{{ t(item.archived ? 'version.restore' : 'version.archive') }}</AppButton>
            <AppButton :aria-describedby="'version-' + item.id" @click="start('delete', item)">{{ t('action.delete') }}</AppButton>
          </template>
        </div>
        <p role="alert" class="text-accent">{{ !open && failedItem === item.id && error ? t(error) : '' }}</p>
      </li>
    </ul>
  </section>
  <AppDialog v-model:open="open" :title="t(titles[action])" :dirty="dirty">
    <form v-if="open" id="version-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <p v-if="action !== 'save'" class="font-bold"><bdi>{{ chosen?.name }}</bdi></p>
      <template v-if="action === 'delete'">
        <p>{{ uses && t('version.uses', { fixes: n(uses.issuesFixedCount ?? 0), affected: n(uses.issuesAffectedCount ?? 0) }) }}</p>
        <p class="mb-4">{{ t('version.deleteText') }}</p>
        <FormField v-if="others.length" :label="t('version.replacement')" :hint="draft.next ? t('version.replacementHint') : undefined"><SearchInput v-model="draft.next" :options="targets" /></FormField>
      </template>
      <template v-else-if="action === 'release'">
        <FormField :label="t('version.releaseDate')" :error="errors.release"><TextInput v-model="draft.release" type="date" /></FormField>
        <FormField v-if="others.length" :label="t('sprint.moveTo')" :hint="t('version.unfinishedText', { count: n(unfinished) })"><SearchInput v-model="draft.next" :options="targets" /></FormField>
      </template>
      <template v-else>
        <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="draft.name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="draft.description" dir="auto" /></FormField>
        <FormRow>
          <FormField :label="t('sprint.starts')"><TextInput v-model="draft.start" type="date" /></FormField>
          <FormField :label="t('version.releaseDate')" :error="errors.release"><TextInput v-model="draft.release" type="date" /></FormField>
        </FormRow>
      </template>
      <p role="alert" class="text-accent">{{ error && t(error) }}</p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="version-form" :variant="action === 'delete' ? 'danger' : 'primary'">{{ t(action === 'delete' ? 'action.delete' : action === 'release' ? 'version.release' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
