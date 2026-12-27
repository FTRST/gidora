<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { isName } from '../projects/rules'
import { trashed } from '../projects/trash'
import TrashNotice from '../projects/TrashNotice.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { eventsOf, linesOf, readSchemes, type NotificationScheme } from './schemes'

const path = '/rest/api/3/notificationscheme'
const { t } = useI18n()
const router = useRouter()
const list = ref<NotificationScheme[]>()
const failed = ref(false)
const open = ref(false)
const removing = ref<NotificationScheme>()
const name = ref('')
const description = ref('')
const copy = ref('')
const nameError = ref('')
const error = ref('')
const trash = ref('')
const busy = ref(false)
const sources = computed(() => [{ value: '', label: t('told.blank') }, ...(list.value ?? []).map((s) => ({ value: String(s.id), label: s.name }))])
const usual = computed(() => String(list.value?.find((s) => s.default)?.id ?? ''))

async function load() {
  failed.value = false
  try {
    list.value = await readSchemes()
    failed.value = !list.value
  } catch {
    failed.value = true
  }
}
onMounted(load)

function start(scheme?: NotificationScheme) {
  if (busy.value) return
  removing.value = scheme
  name.value = description.value = nameError.value = error.value = trash.value = ''
  copy.value = usual.value
  open.value = true
}

async function remove(scheme: NotificationScheme) {
  const { error: problem, response } = await api.DELETE(`${path}/{notificationSchemeId}`, { params: { path: { notificationSchemeId: String(scheme.id) } } })
  if (response.ok || response.status === 404) {
    open.value = false
    await load()
    void catchFocus(() => document.querySelector('main h1'))
  } else if (!(trash.value = trashed(problem))) error.value = response.status === 400 ? 'schemes.inUse' : 'issue.saveFailed'
}

async function create() {
  let events: ReturnType<typeof eventsOf> = []
  if (copy.value) {
    const { data, response } = await api.GET(`${path}/{id}`, { params: { path: { id: Number(copy.value) }, query: { expand: 'all' } } })
    if (!data) {
      error.value = response.status === 404 ? 'told.missing' : 'issue.saveFailed'
      return
    }
    // A field in the trash can stay in a scheme, but not get into a new one.
    events = eventsOf(linesOf(data as NotificationScheme).filter(({ recipient }) => recipient.notificationType !== 'UserCustomField' || recipient.field))
  }
  const { data, error: problem } = await api.POST(path, { body: { name: name.value.trim(), description: description.value, notificationSchemeEvents: events } })
  if (data) {
    open.value = false
    return await router.push(`/people/notifications/${data.id}`)
  }
  if ((problem as Schemas['ErrorCollection'] | undefined)?.errors?.name) nameError.value = 'schemes.taken'
  else error.value = 'issue.saveFailed'
}

async function save() {
  if (busy.value) return
  nameError.value = error.value = trash.value = ''
  if (!removing.value && !isName(name.value.trim())) {
    nameError.value = 'project.nameWrong'
    return focusError('#notification-scheme')
  }
  busy.value = true
  try {
    await (removing.value ? remove(removing.value) : create())
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
  if (nameError.value) void focusError('#notification-scheme')
}
</script>

<template>
  <PageHeader :title="t('told.title')">
    <AppButton v-if="list && !failed" @click="start()">{{ t('schemes.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!list" />
  <template v-else>
    <p class="mb-3 max-w-prose">{{ t('told.about') }}</p>
    <p class="mb-4 max-w-prose">{{ t('told.own') }}</p>
    <ul class="max-w-3xl">
      <li v-for="s in list" :key="s.id" class="flex flex-wrap items-center gap-2 border-t border-hair py-3 wrap-anywhere">
        <div class="min-w-0 grow basis-64">
          <RouterLink :id="`scheme-${s.id}`" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/people/notifications/${s.id}`"><bdi>{{ s.name }}</bdi></RouterLink>
          <p v-if="s.default">{{ t('schemes.default') }}</p>
          <p v-if="s.description" class="whitespace-pre-line"><bdi>{{ s.description }}</bdi></p>
          <p class="text-muted">{{ t('schemes.projects', { count: s.projects.length }) }}</p>
        </div>
        <AppButton v-if="!s.default && !s.projects.length" :aria-describedby="`scheme-${s.id}`" @click="start(s)">{{ t('action.delete') }}</AppButton>
      </li>
    </ul>
  </template>
  <AppDialog v-model:open="open" :title="t(removing ? 'schemes.delete' : 'schemes.add')" :dirty="!removing && !!(name || description || copy !== usual)">
    <form id="notification-scheme" novalidate @submit.prevent="save">
      <p v-if="removing" class="wrap-anywhere"><bdi class="font-bold">{{ removing.name }}</bdi></p>
      <template v-else>
        <FormField :label="t('project.name')" :error="nameError && t(nameError)"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('issue.description')"><TextArea v-model="description" /></FormField>
        <FormField :label="t('workflow.copy')"><SelectInput v-model="copy" dir="auto" :options="sources" /></FormField>
      </template>
      <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      <TrashNotice :projects="trash" />
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="notification-scheme" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.create') }}</AppButton>
    </template>
  </AppDialog>
</template>
