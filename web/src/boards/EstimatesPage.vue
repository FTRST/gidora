<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
import { catchFocus } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import { usePermissions } from '../projects/permissions'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import type { EstimateField } from './estimates'

const path = '/rest/gidora/1/project/{projectIdOrKey}/estimation'
const { t } = useI18n()
const session = useSessionStore()
const route = useRoute()
const project = computed(() => String(route.params.key))
const { can, failed: permissionsFailed, missing, pending, loadPermissions } = usePermissions('projectKey', () => project.value)
const fields = ref<EstimateField[]>([])
const saved = ref('')
const chosen = ref('')
const status = ref<'loading' | 'ready' | 'missing' | 'failed'>('loading')
const busy = ref(false)
const message = ref('')
const error = ref('')
const options = computed(() => [{ value: '', label: t('estimate.off') }, ...fields.value.map((f) => ({ value: f.id, label: f.name }))])
useUnsaved(() => status.value === 'ready' && chosen.value !== saved.value)

async function load() {
  status.value = 'loading'
  message.value = error.value = ''
  const wanted = project.value
  try {
    const { data, response } = await api.GET(path, { params: { path: { projectIdOrKey: wanted } } })
    if (wanted !== project.value) return
    if (data) {
      fields.value = data.fields
      saved.value = chosen.value = data.fieldId ?? ''
    }
    status.value = data ? 'ready' : response.status === 404 ? 'missing' : 'failed'
  } catch {
    if (wanted === project.value) status.value = 'failed'
  }
}
watch(project, load, { immediate: true })

async function send(work: () => Promise<string>) {
  if (busy.value) return
  busy.value = true
  message.value = error.value = ''
  try {
    message.value = await work()
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}

const save = () => send(async () => {
  const fieldId = chosen.value
  const { response } = await api.PUT(path, { params: { path: { projectIdOrKey: project.value } }, body: { fieldId: fieldId || null } })
  if (response.status === 400) {
    error.value = t('estimate.stale')
    return ''
  }
  if (!response.ok) throw new Error()
  saved.value = fieldId
  return t('estimate.saved')
})

const create = () => send(async () => {
  const name = t('estimate.label')
  const { data } = await api.POST('/rest/api/3/field', { body: { name, type: 'com.atlassian.jira.plugin.system.customfieldtypes:float' } })
  if (!data?.id) throw new Error()
  fields.value = [{ id: data.id, name }]
  chosen.value = data.id
  void catchFocus(() => document.querySelector<HTMLElement>('#estimates select'))
  return t('estimate.created', { name })
})
</script>

<template>
  <PageHeader :title="t('estimate.title')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/board', query: { project } }">{{ t('nav.board') }}</RouterLink>
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="{ path: '/backlog', query: { project } }">{{ t('nav.backlog') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="status === 'missing' || missing" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <EmptyState v-else-if="status === 'failed' || permissionsFailed" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="load(); loadPermissions()">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <LoadingSpinner v-else-if="pending || status === 'loading'" />
  <p v-else-if="!can('ADMINISTER_PROJECTS')" class="max-w-prose">{{ t('estimate.denied') }}</p>
  <form v-else id="estimates" class="max-w-xl wrap-anywhere" novalidate @submit.prevent="save">
    <p class="mb-4 max-w-prose">{{ t('estimate.about') }}</p>
    <template v-if="!fields.length">
      <p class="mb-4 max-w-prose">{{ t(session.administrator ? 'estimate.noField' : 'estimate.askAdmin') }}</p>
      <AppButton v-if="session.administrator" @click="create">{{ t('estimate.create') }}</AppButton>
    </template>
    <template v-else>
      <FormField :label="t('estimate.field')" :hint="t('estimate.screens')">
        <SelectInput v-model="chosen" dir="auto" :options="options" @update:model-value="message = error = ''" />
      </FormField>
      <AppButton type="submit" variant="primary">{{ t('action.save') }}</AppButton>
    </template>
    <p role="status" class="mt-2 font-bold">{{ message }}</p>
    <p role="alert" class="font-bold text-accent">{{ error }}</p>
  </form>
</template>
