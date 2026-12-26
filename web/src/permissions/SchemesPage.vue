<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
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
import { schemePath, type Scheme } from './schemes'

const { t } = useI18n()
const router = useRouter()
const list = ref<Scheme[]>()
const failed = ref(false)
const open = ref(false)
const removing = ref<Scheme>()
const choosing = ref<Scheme>()
const name = ref('')
const description = ref('')
const copy = ref('')
const nameError = ref('')
const error = ref('')
const trash = ref('')
const busy = ref(false)
const sources = computed(() => [{ value: '', label: t('schemes.blank') }, ...(list.value ?? []).map((s) => ({ value: String(s.id), label: s.name }))])
const usual = computed(() => String(list.value?.find((s) => s.default)?.id ?? ''))

async function load() {
  failed.value = false
  try {
    const { data } = await api.GET('/rest/api/3/permissionscheme')
    list.value = data?.permissionSchemes as Scheme[] | undefined
    failed.value = !data
  } catch {
    failed.value = true
  }
}
onMounted(load)

function start(scheme?: Scheme, choose = false) {
  if (busy.value) return
  choosing.value = choose ? scheme : undefined
  removing.value = choose ? undefined : scheme
  name.value = description.value = nameError.value = error.value = ''
  copy.value = usual.value
  trash.value = ''
  open.value = true
}

async function save() {
  if (busy.value) return
  nameError.value = error.value = trash.value = ''
  if (!choosing.value && !removing.value && !isName(name.value.trim())) {
    nameError.value = 'project.nameWrong'
    return focusError('#scheme')
  }
  busy.value = true
  try {
    if (choosing.value) {
      const { response } = await api.PUT('/rest/gidora/1/permissionscheme/{schemeId}/default', { params: { path: { schemeId: choosing.value.id } } })
      if (!response.ok) {
        error.value = response.status === 404 ? 'schemes.missing' : 'issue.saveFailed'
        return
      }
      open.value = false
      await load()
      void catchFocus(() => document.querySelector('main h1'))
      return
    }
    if (removing.value) {
      const { error: problem, response } = await api.DELETE(schemePath, { params: { path: { schemeId: removing.value.id } } })
      if (response.ok || response.status === 404) {
        open.value = false
        await load()
        void catchFocus(() => document.querySelector('main h1'))
      } else if (!(trash.value = trashed(problem))) error.value = response.status === 409 ? 'schemes.inUse' : 'issue.saveFailed'
      return
    }
    const source = copy.value
      ? await api.GET('/rest/api/3/permissionscheme/{schemeId}/permission', { params: { path: { schemeId: Number(copy.value) } } })
      : { data: { permissions: [] }, response: { status: 200 } }
    if (!source.data) {
      error.value = source.response.status === 404 ? 'schemes.missing' : 'issue.saveFailed'
      return
    }
    const { data, response } = await api.POST('/rest/api/3/permissionscheme', {
      body: { name: name.value.trim(), description: description.value, permissions: source.data.permissions ?? [] },
    })
    if (data) {
      open.value = false
      return await router.push(`/people/permissions/${data.id}`)
    }
    if (response.status === 409) nameError.value = 'schemes.taken'
    else error.value = 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
  if (nameError.value) void focusError('#scheme')
}
</script>

<template>
  <PageHeader :title="t('schemes.title')">
    <AppButton v-if="list && !failed" @click="start()">{{ t('schemes.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!list" />
  <template v-else>
    <p class="mb-4 max-w-prose">{{ t('schemes.about') }}</p>
    <ul class="max-w-3xl">
      <li v-for="s in list" :key="s.id" class="flex flex-wrap items-center gap-2 border-t border-hair py-3 wrap-anywhere">
        <div class="min-w-0 grow basis-64">
          <RouterLink :id="`scheme-${s.id}`" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/people/permissions/${s.id}`"><bdi>{{ s.name }}</bdi></RouterLink>
          <p v-if="s.default">{{ t('schemes.default') }}</p>
          <p v-if="s.description" class="whitespace-pre-line"><bdi>{{ s.description }}</bdi></p>
          <p class="text-muted">{{ t('schemes.projects', { count: s.projects }) }}</p>
        </div>
        <AppButton v-if="!s.default" :aria-describedby="`scheme-${s.id}`" @click="start(s, true)">{{ t('schemes.makeDefault') }}</AppButton>
        <AppButton v-if="!s.default && !s.projects" :aria-describedby="`scheme-${s.id}`" @click="start(s)">{{ t('action.delete') }}</AppButton>
      </li>
    </ul>
  </template>
  <AppDialog v-model:open="open" :title="t(choosing ? 'schemes.makeDefault' : removing ? 'schemes.delete' : 'schemes.add')" :dirty="!choosing && !removing && !!(name || description || copy !== usual)">
    <form id="scheme" novalidate @submit.prevent="save">
      <p v-if="choosing" class="wrap-anywhere"><bdi class="font-bold">{{ choosing.name }}</bdi> · {{ t('schemes.future') }}</p>
      <p v-else-if="removing" class="wrap-anywhere"><bdi class="font-bold">{{ removing.name }}</bdi></p>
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
      <AppButton type="submit" form="scheme" :variant="removing ? 'danger' : 'primary'">{{ t(choosing ? 'schemes.makeDefault' : removing ? 'action.delete' : 'action.create') }}</AppButton>
    </template>
  </AppDialog>
</template>
