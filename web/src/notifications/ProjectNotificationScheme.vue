<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import { linesOf, readSchemes, type NotificationScheme } from './schemes'
import SchemeRecipients from './SchemeRecipients.vue'

// For people who can manage the project. Only server administrators choose the scheme.
const props = defineProps<{ project: string }>()
const { t } = useI18n()
const session = useSessionStore()
const scheme = ref<NotificationScheme>()
const failed = ref(false)
const open = ref(false)
const busy = ref(false)
const error = ref('')
const all = ref<NotificationScheme[]>([])
const selected = ref('')

async function load() {
  failed.value = false
  try {
    const { data } = await api.GET('/rest/api/3/project/{projectKeyOrId}/notificationscheme', { params: { path: { projectKeyOrId: props.project }, query: { expand: 'all' } } })
    scheme.value = data as NotificationScheme | undefined
    failed.value = !data
  } catch {
    failed.value = true
  }
}
onMounted(load)

async function start() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const list = await readSchemes()
    if (list) {
      all.value = list
      selected.value = String(scheme.value?.id)
      open.value = true
    } else failed.value = true
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}

async function save() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const { response } = await api.PUT('/rest/api/3/project/{projectIdOrKey}', { params: { path: { projectIdOrKey: props.project } }, body: { notificationScheme: Number(selected.value) } })
    if (response.ok) {
      open.value = false
      await load()
    } else error.value = response.status === 400 ? 'told.missing' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="min-w-0 wrap-anywhere">
    <h2 class="text-lg">{{ t('told.one') }}</h2>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!scheme" />
    <template v-else>
      <p class="mb-2">
        <RouterLink v-if="session.administrator" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/people/notifications/${scheme.id}`"><bdi>{{ scheme.name }}</bdi></RouterLink>
        <bdi v-else>{{ scheme.name }}</bdi>
      </p>
      <p class="mb-3 max-w-prose">{{ t('told.own') }}</p>
      <AppButton v-if="session.administrator" @click="start">{{ t('told.change') }}</AppButton>
      <details class="mt-2">
        <summary class="min-h-11 cursor-pointer py-2.5 font-bold">{{ t('told.who') }}</summary>
        <SchemeRecipients :lines="linesOf(scheme)" />
      </details>
    </template>
    <AppDialog v-model:open="open" :title="t('told.change')" :dirty="selected !== String(scheme?.id)">
      <form id="project-notification-scheme" @submit.prevent="save">
        <FormField :label="t('told.one')"><SelectInput v-model="selected" dir="auto" :disabled="busy" :options="all.map((s) => ({ value: String(s.id), label: s.name }))" /></FormField>
        <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="project-notification-scheme" variant="primary">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
