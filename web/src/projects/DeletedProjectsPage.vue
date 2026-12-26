<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus, focusError, showMore } from '../app/focus'
import { useNames } from '../issues/names'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'
import { isKey } from './rules'

type Project = Schemas['Project']
const { t } = useI18n()
const { formatTime } = useDates()
const display = useNames()

const found = ref<Project[]>()
const total = ref(0)
const failed = ref(false)
const list = useTemplateRef<HTMLElement>('list')
async function load(more = false) {
  failed.value = false
  if (!more) found.value = undefined
  try {
    const { data } = await api.GET('/rest/api/3/project/search', { params: { query: {
      status: ['deleted'], orderBy: '-deletedDate', startAt: found.value?.length ?? 0, maxResults: 50,
    } } })
    if (!data?.values) throw new Error()
    found.value = [...(found.value ?? []), ...data.values]
    total.value = data.total ?? 0
  } catch {
    failed.value = true
  }
}
void load()

function deleted({ deletedDate, deletedBy }: Project) {
  const date = formatTime(deletedDate ?? '')
  return deletedBy?.displayName ? t('trash.deletedBy', { date, name: isolate(deletedBy.displayName) }) : t('trash.deleted', { date })
}

const open = ref(false)
const removing = ref(false)
const chosen = ref<Project>()
const key = ref('')
const needsKey = ref(false)
const keyError = ref('')
const error = ref('')
const done = ref<{ name: string; result: Schemas['RestoredProject'] }>()
const dirty = computed(() => !removing.value && !!key.value)
let busy = false

function start(project: Project, remove = false) {
  if (busy) return
  chosen.value = project
  removing.value = remove
  key.value = keyError.value = error.value = ''
  needsKey.value = false
  open.value = true
}

async function restore(project: Project) {
  const { data, error: problem, response } = await api.POST('/rest/gidora/1/project/{projectIdOrKey}/restore', {
    params: { path: { projectIdOrKey: project.id! } }, body: needsKey.value ? { key: key.value.trim().toUpperCase() } : {},
  })
  if (data) {
    done.value = { name: project.name ?? '', result: data }
    return true
  }
  const errors = (problem as Schemas['ErrorCollection'] | undefined)?.errors
  if (errors?.projectKey) {
    needsKey.value = true
    keyError.value = 'project.keyTaken'
    void focusError('#trash-form')
  } else error.value = errors?.import ? 'trash.unfinished' : response.status === 404 ? 'trash.gone' : 'issue.saveFailed'
  return false
}

async function remove(project: Project) {
  const { response } = await api.DELETE('/rest/api/3/project/{projectIdOrKey}', { params: { path: { projectIdOrKey: project.id! }, query: { enableUndo: false } } })
  // Someone else may have been faster.
  if (response.ok || response.status === 404) return true
  error.value = 'issue.saveFailed'
  return false
}

async function submit() {
  const project = chosen.value
  if (busy || !project) return
  keyError.value = error.value = ''
  if (removing.value && key.value.trim() !== project.key) keyError.value = 'trash.mismatch'
  else if (needsKey.value && !isKey(key.value.trim().toUpperCase())) keyError.value = 'project.keyWrong'
  if (keyError.value) return focusError('#trash-form')
  busy = true
  try {
    if (!await (removing.value ? remove(project) : restore(project))) return
    if (removing.value) done.value = undefined
    open.value = false
    await load()
    void catchFocus(() => document.querySelector<HTMLElement>('#restored a') ?? document.querySelector<HTMLElement>('main h1'))
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <PageHeader :title="t('trash.title')">
    <RouterLink to="/projects" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('nav.projects') }}</RouterLink>
  </PageHeader>
  <div class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('trash.about') }}</p>
    <div id="restored" role="status">
      <div v-if="done" class="mb-6 rounded border border-rule p-4">
        <p class="font-bold">{{ t('trash.restored', { name: isolate(done.name) }) }}</p>
        <ul v-if="done.result.statuses.length || done.result.leftBacklog || done.result.lostKeys.length" class="mt-2 list-inside list-disc">
          <li v-for="s in done.result.statuses" :key="s.from">{{ t('trash.status', { from: isolate(display('status', s.from)), to: isolate(display('status', s.to)), count: s.issues }) }}</li>
          <li v-if="done.result.leftBacklog">{{ t('trash.backlog', { count: done.result.leftBacklog }) }}</li>
          <li v-if="done.result.lostKeys.length">{{ t('trash.lostKeys') }} <bdi>{{ done.result.lostKeys.join(', ') }}</bdi></li>
        </ul>
        <RouterLink :to="`/projects/${done.result.key}`" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('trash.open') }}</RouterLink>
      </div>
    </div>
    <ul v-if="found?.length" ref="list">
      <li v-for="project in found" :key="project.id" class="border-t border-hair py-4">
        <p :id="`deleted-${project.id}`"><bdi class="font-bold">{{ project.name }}</bdi> · <bdi>{{ project.key }}</bdi></p>
        <p class="text-sm text-muted">{{ t('project.ledBy', { name: isolate(project.lead?.displayName) }) }}</p>
        <p class="text-sm text-muted">{{ deleted(project) }}</p>
        <div class="mt-2 flex flex-wrap gap-2">
          <AppButton :aria-describedby="`deleted-${project.id}`" @click="start(project)">{{ t('fields.restore') }}</AppButton>
          <AppButton variant="danger" :aria-describedby="`deleted-${project.id}`" @click="start(project, true)">{{ t('fields.remove') }}</AppButton>
        </div>
      </li>
    </ul>
    <EmptyState v-if="failed" class="mt-4" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load(!!found)">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!found" />
    <EmptyState v-else-if="!found.length" :title="t('trash.empty')" />
    <AppButton v-else-if="found.length < total" class="mt-4" @click="showMore(() => list, () => load(true))">{{ t('project.more') }}</AppButton>
  </div>
  <AppDialog v-model:open="open" :title="t(removing ? 'trash.remove' : 'trash.restore')" :dirty="dirty">
    <form v-if="chosen" id="trash-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <p class="mb-3"><bdi class="font-bold">{{ chosen.name }}</bdi> · <bdi>{{ chosen.key }}</bdi></p>
      <p class="mb-3">{{ t(removing ? 'trash.warning' : needsKey ? 'trash.newKey' : 'trash.visible') }}</p>
      <FormField v-if="removing || needsKey" :label="t(removing ? 'trash.confirm' : 'project.key')" :error="keyError && t(keyError)">
        <TextInput v-model="key" dir="ltr" autocomplete="off" autocapitalize="characters" />
      </FormField>
    </form>
    <template #footer="{ close }">
      <p role="alert" class="grow font-bold text-accent">{{ error && t(error) }}</p>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="trash-form" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'fields.remove' : 'fields.restore') }}</AppButton>
    </template>
  </AppDialog>
</template>
