<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import { kinds, useChoices, type Choice, type Kind } from './choices'

type Project = Schemas['ProjectNotificationSettings']
type Choices = Record<Kind, Choice | 'general'>
const path = '/rest/gidora/1/notification-settings/project'
const { t } = useI18n()
const { shown, name, options } = useChoices()
const list = ref<Project[]>()
const failed = ref(false)
const heading = useTemplateRef<HTMLElement>('heading')

const open = ref(false)
const busy = ref(false)
const chosen = ref('')
const changing = ref<Project>()
const nothing = (): Choices => ({ assignment: 'general', mention: 'general', status: 'general', comment: 'general', update: 'general', message: 'general', rule: 'general' })
const before = ref(nothing())
const draft = ref(nothing())
const projects = ref<{ value: string; label: string }[]>()
const projectsFailed = ref(false)
const projectError = ref('')
const error = ref('')
const changed = computed(() => kinds.filter((k) => draft.value[k] !== before.value[k]))
const dirty = computed(() => changed.value.length > 0 || (!changing.value && !!chosen.value))
const all = computed(() => [{ value: 'general', label: t('projectNotify.general') }, ...options()])
const label = (kind: Kind) => `notify.${kind}`
const own = (p: Project) => kinds.filter((k) => (p.choices[k] ?? 'general') !== 'general')

async function load() {
  failed.value = false
  try {
    list.value = (await api.GET(path)).data
    failed.value = !list.value
  } catch {
    failed.value = true
  }
}
onMounted(load)

async function loadProjects() {
  projectsFailed.value = false
  projects.value = undefined
  const found: { value: string; label: string }[] = []
  try {
    for (;;) {
      const { data } = await api.GET('/rest/api/3/project/search', { params: { query: { startAt: found.length, maxResults: 100, orderBy: 'name' } } })
      if (!data?.values) throw new Error()
      found.push(...data.values.map((p) => ({ value: p.id ?? '', label: `${p.name} (${p.key})` })))
      if (!data.values.length || found.length >= (data.total ?? 0)) break
    }
    projects.value = found
  } catch {
    projectsFailed.value = true
  }
}

function start(project?: Project) {
  if (busy.value) return
  changing.value = project
  choose(project?.id ?? '')
  projectError.value = error.value = ''
  open.value = true
  if (!project) void loadProjects()
}

// Someone may choose a project that has choices already.
function choose(id: string) {
  chosen.value = id
  before.value = { ...nothing(), ...list.value?.find((p) => p.id === id)?.choices }
  draft.value = { ...before.value }
}

async function save() {
  if (busy.value) return
  projectError.value = error.value = ''
  if (!chosen.value) {
    projectError.value = 'projectNotify.choose'
    return focusError('#project-notifications')
  }
  busy.value = true
  try {
    const { response } = await api.PUT(`${path}/{projectIdOrKey}`, {
      params: { path: { projectIdOrKey: chosen.value } },
      body: Object.fromEntries(changed.value.map((k) => [k, draft.value[k]])),
    })
    if (response.ok) {
      open.value = false
      await load()
      // The button that opened the dialog may have gone with its project.
      void catchFocus(() => heading.value)
    } else error.value = response.status === 404 ? 'projectNotify.gone' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="min-w-0 wrap-anywhere">
    <h2 ref="heading" tabindex="-1" class="mb-3 text-lg">{{ t('projectNotify.title') }}</h2>
    <p class="mb-3">{{ t('projectNotify.about') }}</p>
    <template v-if="failed">
      <p role="alert" class="mb-2 font-bold text-accent">{{ t('error.text') }}</p>
      <AppButton @click="load">{{ t('error.retry') }}</AppButton>
    </template>
    <LoadingSpinner v-else-if="!list" />
    <template v-else>
      <ul v-if="list.length" class="mb-4">
        <li v-for="p in list" :key="p.id" class="flex flex-wrap items-center gap-2 border-t border-hair py-3">
          <div class="min-w-0 grow basis-64">
            <p class="font-bold"><bdi>{{ p.name }}</bdi> (<bdi>{{ p.key }}</bdi>)</p>
            <ul>
              <li v-for="k in own(p)" :key="k">{{ t(label(k)) }}: {{ name(p.choices[k]!) }}</li>
            </ul>
          </div>
          <AppButton :aria-label="t('projectNotify.changeFor', { name: p.name })" @click="start(p)">{{ t('projectNotify.change') }}</AppButton>
        </li>
      </ul>
      <AppButton @click="start()">{{ t('projectNotify.add') }}</AppButton>
    </template>

    <AppDialog v-model:open="open" :title="t('projectNotify.dialog')" :dirty="dirty">
      <form id="project-notifications" @submit.prevent="save">
        <p v-if="changing" class="mb-3 font-bold"><bdi>{{ changing.name }}</bdi> (<bdi>{{ changing.key }}</bdi>)</p>
        <template v-else-if="projectsFailed">
          <p role="alert" class="mb-2 font-bold text-accent">{{ t('error.text') }}</p>
          <AppButton @click="loadProjects">{{ t('error.retry') }}</AppButton>
        </template>
        <LoadingSpinner v-else-if="!projects" />
        <p v-else-if="!projects.length">{{ t('project.none') }}</p>
        <FormField v-else :label="t('issue.project')" :error="projectError && t(projectError)">
          <SelectInput :model-value="chosen" :options="[{ value: '', label: t('projectNotify.pick'), disabled: true }, ...projects]" @update:model-value="choose" />
        </FormField>
        <template v-if="changing || projects?.length">
          <FormField v-for="k in kinds" :key="k" :label="t(label(k))">
            <SelectInput :model-value="shown(draft[k])" :options="all" @update:model-value="draft[k] = $event as Choice | 'general'" />
          </FormField>
        </template>
      </form>
      <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="project-notifications" variant="primary" :aria-busy="busy">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
