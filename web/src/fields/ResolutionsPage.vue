<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useNames } from '../issues/names'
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
import { all, failure } from './fields'

type Resolution = Schemas['ResolutionJsonBean']
const { t } = useI18n()
const names = useNames()
const items = ref<Resolution[]>()
const failed = ref(false)
const open = ref(false)
const chosen = ref<Resolution>()
const removing = ref(false)
const name = ref('')
const description = ref('')
const replacement = ref('')
const errors = ref<Record<string, string>>({})
const error = ref('')
const trash = ref('')
/** The entry whose button failed. */
const failedItem = ref<Resolution>()
const label = (r?: Resolution) => names('resolution', r?.name)
const title = computed(() => 'resolution.' + (removing.value ? 'delete' : chosen.value ? 'edit' : 'add'))
const dirty = computed(() => removing.value ? !!replacement.value
  : name.value !== (chosen.value?.name ?? '') || description.value !== (chosen.value?.description ?? ''))
const others = computed(() => [{ value: '', label: t('resolution.choose') },
  ...(items.value ?? []).filter((r) => r.id !== chosen.value?.id).map((r) => ({ value: r.id!, label: label(r) }))])
let busy = false

async function load() {
  failed.value = false
  try {
    items.value = await all<Resolution>((startAt) => api.GET('/rest/api/3/resolution/search', { params: { query: { startAt: String(startAt), maxResults: '50' } } }))
  } catch {
    items.value = undefined
    failed.value = true
  }
}
void load()

function start(item?: Resolution, remove = false) {
  if (busy) return
  chosen.value = item
  removing.value = remove
  name.value = item?.name ?? ''
  description.value = item?.description ?? ''
  replacement.value = error.value = trash.value = ''
  failedItem.value = undefined
  errors.value = {}
  open.value = true
}

type Action = 'save' | 'delete' | 'default' | 'up' | 'down'
function send(action: Action, item?: Resolution) {
  const body = { name: name.value.trim(), description: description.value.trim() }
  if (!item) return api.POST('/rest/api/3/resolution', { body })
  const id = item.id!
  switch (action) {
    case 'save': return api.PUT('/rest/api/3/resolution/{id}', { params: { path: { id } }, body })
    case 'delete': return api.DELETE('/rest/api/3/resolution/{id}', { params: { path: { id }, query: { replaceWith: replacement.value } } })
    case 'default': return api.PUT('/rest/api/3/resolution/default', { body: { id } })
    default: {
      const after = items.value![items.value!.indexOf(item) + (action === 'up' ? -2 : 1)]
      return api.PUT('/rest/api/3/resolution/move', { body: { ids: [id], ...(after ? { after: after.id } : { position: 'First' }) } })
    }
  }
}

async function change(action: Action, item?: Resolution) {
  if (busy) return
  busy = true
  error.value = trash.value = ''
  errors.value = {}
  failedItem.value = open.value ? undefined : item
  try {
    const { response, error: problem } = await send(action, item)
    // 303 leads to the finished task of the deletion.
    if (response.ok || (action === 'delete' && response.status === 303)) {
      await load()
      open.value = false
      void catchFocus(() => document.getElementById('resolution-' + item?.id) ?? document.querySelector('main h1'))
      return
    }
    const refused = (problem as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    trash.value = trashed(problem)
    if (refused.name) errors.value.name = t('resolution.invalid')
    if (refused.description) errors.value.description = t('resolution.tooLong')
    if (Object.keys(errors.value).length) void focusError('#resolution-form')
    else if (!trash.value) error.value = failure(response.status)
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}

function submit() {
  const wrong: Record<string, string> = {}
  if (removing.value) {
    if (!replacement.value) wrong.replacement = t('resolution.choose')
  } else {
    const text = name.value.trim()
    const taken = items.value?.some((r) => r.id !== chosen.value?.id && r.name!.toLowerCase() === text.toLowerCase())
    if (!text || [...text].length > 60 || taken) wrong.name = t('resolution.invalid')
    if ([...description.value.trim()].length > 255) wrong.description = t('resolution.tooLong')
  }
  if (Object.keys(wrong).length) {
    errors.value = wrong
    return focusError('#resolution-form')
  }
  return change(removing.value ? 'delete' : 'save', chosen.value)
}
</script>

<template>
  <PageHeader :title="t('resolution.title')">
    <AppButton v-if="items" @click="start()">{{ t('resolution.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!items" />
  <section v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('resolution.explanation') }}</p>
    <ol class="list-inside list-decimal">
      <li v-for="(item, i) in items" :key="item.id" class="border-t border-hair py-4">
        <bdi :id="'resolution-' + item.id" class="font-bold" tabindex="-1">{{ label(item) }}</bdi>
        <span v-if="item.default"> · {{ t('resolution.default') }}</span>
        <p v-if="item.description" class="whitespace-pre-wrap"><bdi>{{ item.description }}</bdi></p>
        <div class="mt-2 flex flex-wrap gap-2">
          <AppButton :aria-describedby="'resolution-' + item.id" @click="start(item)">{{ t('resolution.edit') }}</AppButton>
          <AppButton v-if="!item.default" :aria-describedby="'resolution-' + item.id" @click="change('default', item)">{{ t('resolution.makeDefault') }}</AppButton>
          <AppButton v-if="i" :aria-describedby="'resolution-' + item.id" @click="change('up', item)">{{ t('fields.up') }}</AppButton>
          <AppButton v-if="i + 1 < items.length" :aria-describedby="'resolution-' + item.id" @click="change('down', item)">{{ t('fields.down') }}</AppButton>
          <AppButton v-if="items.length > 1" :aria-describedby="'resolution-' + item.id" @click="start(item, true)">{{ t('action.delete') }}</AppButton>
        </div>
        <p role="alert" class="text-accent">{{ failedItem === item && error ? t(error) : '' }}</p>
      </li>
    </ol>
  </section>
  <AppDialog v-model:open="open" :title="t(title)" :dirty="dirty">
    <form v-if="open" id="resolution-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <template v-if="removing">
        <p class="font-bold"><bdi>{{ label(chosen) }}</bdi></p>
        <p class="mb-4">{{ t(chosen?.default ? 'resolution.replaceDefault' : 'resolution.replace') }}</p>
        <FormField :label="t('resolution.replacement') + ' *'" :error="errors.replacement"><SelectInput v-model="replacement" :options="others" /></FormField>
      </template>
      <template v-else>
        <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('issue.description')" :error="errors.description"><TextArea v-model="description" /></FormField>
      </template>
      <p role="alert" class="text-accent">{{ error && t(error) }}</p>
      <TrashNotice :projects="trash" />
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="resolution-form" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
