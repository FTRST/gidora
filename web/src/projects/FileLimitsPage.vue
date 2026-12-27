<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import InlineEdit from '../ui/InlineEdit.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'
import { isFull, toBytes, toMiB, useLimits } from './files'

// What the files of every project use, also in the trash, and the limits that
// server administrators set for them.
type Project = Schemas['ProjectFileUse']
const { t } = useI18n()
const { size, limit, limitText } = useLimits()

const found = ref<Schemas['FileLimits']>()
const failed = ref(false)
async function load() {
  failed.value = false
  try {
    found.value = (await api.GET('/rest/gidora/1/files')).data
    failed.value = !found.value
  } catch {
    failed.value = true
  }
}
void load()

const fallback = () => found.value?.defaultLimit ?? null
/** What is typed for each limit: under the ID of its project, and under '' for the default. */
const typed = ref<Record<string, string>>({})
function start(project?: Project) {
  typed.value[project?.id ?? ''] = toMiB(project ? project.limit : fallback())
}

/** Saves the default limit, or the limit of a project. Returns what is wrong. */
async function save(project?: Project) {
  const bytes = toBytes(typed.value[project?.id ?? ''] ?? '')
  if (bytes === undefined) return t('files.wrong')
  try {
    const { response } = project
      ? await api.PUT('/rest/gidora/1/project/{projectIdOrKey}/files', { params: { path: { projectIdOrKey: project.id } }, body: { limit: bytes } })
      : await api.PUT('/rest/gidora/1/files', { body: { limit: bytes } })
    // The project went to the trash, or for good, after the list was loaded.
    if (response.status === 404) return t('files.gone')
    if (!response.ok) return t('issue.saveFailed')
  } catch {
    return t('issue.saveFailed')
  }
  if (project) project.limit = bytes
  else if (found.value) found.value.defaultLimit = bytes
}
</script>

<template>
  <PageHeader :title="t('files.title')">
    <RouterLink to="/projects" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('nav.projects') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!found" />
  <div v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('files.about') }}</p>
    <InlineEdit :label="t('files.default')" :hint="t('files.defaultHint')" :save="() => save()" @start="start()">
      {{ limit(found.defaultLimit) }}
      <template #editor><TextInput v-model="typed['']" inputmode="numeric" autocomplete="off" /></template>
    </InlineEdit>
    <ul class="mt-4">
      <li v-for="project in found.projects" :key="project.id" class="border-t border-hair py-4">
        <p><bdi class="font-bold">{{ project.name }}</bdi> · <bdi>{{ project.key }}</bdi><template v-if="project.deleted"> · {{ t('files.trash') }}</template></p>
        <p>{{ t('files.used', { size: size(project.used) }) }}</p>
        <!-- A thick rule and words, not a color. -->
        <p v-if="isFull(project.used, project.limit ?? found.defaultLimit)" class="my-2 border-s-4 border-rule ps-3 font-bold">{{ t('files.full') }}</p>
        <!-- The server refuses a new limit for a project in the trash, so there is nothing to edit with. -->
        <InlineEdit :label="t('files.limitOf', { key: project.key })" :hint="t('files.ownHint')" :save="project.deleted ? undefined : () => save(project)" @start="start(project)">
          {{ limitText(project.limit, found.defaultLimit) }}
          <template #editor><TextInput v-model="typed[project.id]" inputmode="numeric" autocomplete="off" /></template>
        </InlineEdit>
      </li>
    </ul>
    <EmptyState v-if="!found.projects.length" :title="t('project.none')" />
  </div>
</template>
