<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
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
const open = ref(false)
const busy = ref(false)
/** The project whose limit changes. Without one, it's the default. */
const chosen = ref<Project>()
const typed = ref('')
const error = ref('')
const before = computed(() => toMiB(chosen.value ? chosen.value.limit : fallback()))
function start(project?: Project) {
  if (busy.value) return
  chosen.value = project
  typed.value = before.value
  error.value = ''
  open.value = true
}
async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = await save(chosen.value) ?? ''
  busy.value = false
  if (error.value) return focusError('#file-limit')
  open.value = false
}

/** Saves the default limit, or the limit of a project. Returns what is wrong. */
async function save(project?: Project) {
  const bytes = toBytes(typed.value)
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
    <section>
      <h2 id="default-limit" class="text-lg">{{ t('files.default') }}</h2>
      <p class="mb-2">{{ limit(found.defaultLimit) }}</p>
      <AppButton aria-describedby="default-limit" @click="start()">{{ t('files.change') }}</AppButton>
    </section>
    <ul class="mt-4">
      <li v-for="project in found.projects" :key="project.id" class="border-t border-hair py-4">
        <p :id="'limit-' + project.id"><bdi class="font-bold">{{ project.name }}</bdi> · <bdi>{{ project.key }}</bdi><template v-if="project.deleted"> · {{ t('files.trash') }}</template></p>
        <p>{{ t('files.used', { size: size(project.used) }) }}</p>
        <p>{{ t('files.limit', { limit: limitText(project.limit, found.defaultLimit) }) }}</p>
        <!-- A thick rule and words, not a color. -->
        <p v-if="isFull(project.used, project.limit ?? found.defaultLimit)" class="my-2 border-s-4 border-rule ps-3 font-bold">{{ t('files.full') }}</p>
        <!-- The server refuses a new limit for a project in the trash, so there is nothing to edit with. -->
        <AppButton v-if="!project.deleted" class="mt-2" :aria-describedby="'limit-' + project.id" @click="start(project)">{{ t('files.change') }}</AppButton>
      </li>
    </ul>
    <EmptyState v-if="!found.projects.length" :title="t('project.none')" />
    <AppDialog v-model:open="open" :title="t('files.change')" :dirty="typed !== before">
      <form v-if="open" id="file-limit" class="wrap-anywhere" novalidate @submit.prevent="submit">
        <p v-if="chosen" class="mb-3"><bdi class="font-bold">{{ chosen.name }}</bdi> · <bdi>{{ chosen.key }}</bdi></p>
        <FormField :label="chosen ? t('files.limitOf', { key: chosen.key }) : t('files.default')" :hint="t(chosen ? 'files.ownHint' : 'files.defaultHint')" :error="error">
          <TextInput v-model="typed" inputmode="numeric" autocomplete="off" />
        </FormField>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="file-limit" variant="primary" :aria-busy="busy">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </div>
</template>
