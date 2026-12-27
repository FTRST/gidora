<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { failure, fields, hasChoices, inMoves, kind, prefix, valid, type Field } from './fields'

const { t } = useI18n()
const lists = ref<Field[][]>()
const failed = ref(false)
async function load() {
  failed.value = false
  try {
    lists.value = await Promise.all([fields(false), fields(true)])
  } catch {
    lists.value = undefined
    failed.value = true
  }
}
void load()

type Action = 'add' | 'edit' | 'trash' | 'restore' | 'remove'
const action = ref<Action>('add')
const title = computed(() => 'fields.' + action.value)
const typeNames = computed<Record<string, string>>(() => ({
  textfield: t('fields.textfield'), textarea: t('fields.textarea'),
  float: t('fields.float'), datepicker: t('fields.datepicker'), datetime: t('fields.datetime'),
  select: t('fields.select'), multiselect: t('fields.multiselect'),
  userpicker: t('fields.userpicker'), multiuserpicker: t('fields.multiuserpicker'),
}))
const open = ref(false)
const chosen = ref<Field>()
const name = ref('')
const description = ref('')
const type = ref('')
const editing = computed(() => action.value === 'add' || action.value === 'edit')
const counting = computed(() => action.value === 'trash' || action.value === 'remove')
const dirty = computed(() => editing.value && (name.value !== (chosen.value?.name ?? '') ||
  description.value !== (chosen.value?.description ?? '') || type.value !== (chosen.value ? kind(chosen.value) : 'textfield')))
const count = ref<number>()
const schemes = ref(0)
const error = ref('')
const nameError = ref('')
const flows = ref('')
let busy = false
let latest = 0

function start(key: Action, field?: Field) {
  if (busy) return
  action.value = key
  chosen.value = field
  name.value = editing.value ? field?.name ?? '' : ''
  description.value = field?.description ?? ''
  type.value = field ? kind(field) : 'textfield'
  error.value = nameError.value = flows.value = ''
  open.value = true
  latest++
  if (counting.value) void usage()
}

async function usage() {
  const mine = latest
  error.value = ''
  count.value = undefined
  try {
    const { data, response } = await api.GET('/rest/gidora/1/field/{fieldId}/usage', { params: { path: { fieldId: chosen.value!.id } } })
    if (mine !== latest) return
    if (data && Number.isSafeInteger(data.count) && data.count >= 0) {
      count.value = data.count
      schemes.value = data.schemes
    } else error.value = response.status === 404 ? 'fields.conflict' : 'error.text'
  } catch {
    if (mine === latest) error.value = 'error.text'
  }
}

async function save() {
  if (action.value === 'add') {
    return api.POST('/rest/api/3/field', { body: { name: name.value, description: description.value, type: prefix + type.value } })
  }
  const field = chosen.value!
  const params = { path: { id: field.id } }
  switch (action.value) {
    case 'edit':
      return api.PUT('/rest/api/3/field/{fieldId}', {
        params: { path: { fieldId: field.id } },
        body: {
          name: name.value === field.name ? undefined : name.value,
          description: description.value === field.description ? undefined : description.value,
        },
      })
    case 'trash': return api.POST('/rest/api/3/field/{id}/trash', { params })
    case 'restore': return api.POST('/rest/api/3/field/{id}/restore', { params })
    case 'remove': return api.DELETE('/rest/api/3/field/{id}', { params })
  }
}

async function submit() {
  if (busy || (counting.value && count.value === undefined)) return
  nameError.value = error.value = flows.value = ''
  if (editing.value && !valid(name.value)) nameError.value = 'filter.invalid'
  if (action.value === 'remove' && name.value !== chosen.value?.name) nameError.value = 'fields.mismatch'
  if (nameError.value) return focusError('#field-form')
  busy = true
  try {
    const { response, error: problem } = await save()
    if (response.ok || (action.value === 'remove' && response.status === 303)) {
      await load()
      open.value = false
      void catchFocus(() => document.getElementById(chosen.value?.id ?? '') ?? document.querySelector('main h1'))
    } else if (response.status === 400 && action.value === 'add') error.value = 'fields.limit'
    else if ((flows.value = inMoves(problem))) error.value = 'actions.fieldInUse'
    else error.value = failure(response.status)
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <PageHeader :title="t('fields.title')">
    <RouterLink to="/fields/projects" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('fields.byProject') }}</RouterLink>
    <AppButton v-if="lists" @click="start('add')">{{ t('fields.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!lists" />
  <section v-for="(list, n) in lists" v-else :key="n" class="mb-8 max-w-3xl wrap-anywhere">
    <h2 class="mb-3 text-xl">{{ t(n ? 'fields.trashed' : 'fields.active') }}</h2>
    <EmptyState v-if="!list.length" :title="t(n ? 'fields.emptyTrash' : 'fields.empty')" />
    <ul v-else>
      <li v-for="field in list" :key="field.id" class="border-t border-hair py-4">
        <p :id="field.id" tabindex="-1"><bdi class="font-bold">{{ field.name }}</bdi> · {{ typeNames[kind(field)] }} · <bdi>{{ field.id }}</bdi></p>
        <p v-if="field.description" class="whitespace-pre-wrap"><bdi>{{ field.description }}</bdi></p>
        <div class="mt-2 flex flex-wrap gap-2">
          <AppButton :aria-describedby="field.id" @click="start(n ? 'restore' : 'edit', field)">{{ t(n ? 'fields.restore' : 'fields.edit') }}</AppButton>
          <RouterLink v-if="!n && hasChoices(field) && field.contextsCount === 1" :to="'/fields/' + field.id" :aria-describedby="field.id" class="inline-flex min-h-11 items-center px-2 font-bold text-accent underline">{{ t('fields.choices') }}</RouterLink>
          <RouterLink v-if="!n" :to="'/fields/' + field.id + '/settings'" :aria-describedby="field.id" class="inline-flex min-h-11 items-center px-2 font-bold text-accent underline">{{ t('fields.settings') }}</RouterLink>
          <AppButton :aria-describedby="field.id" :variant="n ? 'danger' : 'secondary'" @click="start(n ? 'remove' : 'trash', field)">{{ t(n ? 'fields.remove' : 'fields.trash') }}</AppButton>
        </div>
      </li>
    </ul>
  </section>
  <AppDialog v-model:open="open" :title="t(title)" :dirty="dirty">
    <form id="field-form" class="wrap-anywhere" @submit.prevent="submit">
      <template v-if="editing">
        <FormField :label="t('project.name')" :error="nameError && t(nameError)"><TextInput v-model="name" dir="auto" /></FormField>
        <FormField v-if="!chosen" :label="t('issue.type')" :hint="t('fields.fixed')">
          <SelectInput v-model="type" :options="Object.entries(typeNames).map(([value, label]) => ({ value, label }))" />
        </FormField>
        <FormField :label="t('issue.description')"><TextArea v-model="description" /></FormField>
      </template>
      <template v-else-if="chosen">
        <p class="font-bold"><bdi class="whitespace-pre-wrap">{{ chosen.name }}</bdi> · <bdi>{{ chosen.id }}</bdi></p>
        <template v-if="counting">
          <p>{{ t(action === 'remove' ? 'fields.warning' : 'fields.hidden') }}</p>
          <p role="status">{{ count === undefined ? '' : t('fields.usage', { count }) }}</p>
          <p v-if="count !== undefined && schemes">{{ t(action === 'trash' ? 'fields.suspendGrants' : 'fields.deleteGrants', { count: schemes }) }}</p>
          <LoadingSpinner v-if="count === undefined && !error" />
          <AppButton v-if="error === 'error.text'" @click="usage">{{ t('error.retry') }}</AppButton>
          <FormField v-if="action === 'remove'" :label="t('fields.confirm')" :error="nameError && t(nameError)">
            <TextArea v-if="chosen.name.includes('\n')" v-model="name" />
            <TextInput v-else v-model="name" dir="auto" autocomplete="off" />
          </FormField>
        </template>
      </template>
      <p role="alert" class="text-accent">{{ error && t(error) }} <bdi>{{ flows }}</bdi></p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="!counting || count !== undefined" type="submit" form="field-form" :variant="action === 'remove' ? 'danger' : 'primary'">{{ t(action === 'edit' ? 'action.save' : title) }}</AppButton>
    </template>
  </AppDialog>
</template>
