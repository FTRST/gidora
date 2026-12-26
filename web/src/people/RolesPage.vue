<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { detailsPath, type RoleDetails } from '../api/roles'
import { catchFocus, focusError } from '../app/focus'
import { useRoleName } from '../issues/names'
import { isName } from '../projects/rules'
import { trashed } from '../projects/trash'
import TrashNotice from '../projects/TrashNotice.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'

const { t } = useI18n()
const label = useRoleName()
const list = ref<Schemas['ProjectRole'][]>()
const failed = ref('')
const busy = ref(false)
const open = ref(false)
const removing = ref(false)
const original = ref<RoleDetails>()
const name = ref('')
const description = ref('')
const makeDefault = ref(false)
const swap = ref('')
const error = ref('')
const nameError = ref('')
const flows = ref('')
const trash = ref('')
const dirty = computed(() => {
  const role = original.value
  if (!role || removing.value) return !!swap.value
  return name.value !== role.name || description.value !== role.description || makeDefault.value !== role.default
})
const replacements = computed(() => [
  { value: '', label: t('roles.choose') },
  ...(list.value ?? []).filter(r => r.id !== original.value?.id).map(r => ({ value: String(r.id), label: label(r) })),
])

async function load() {
  failed.value = ''
  try {
    const { data } = await api.GET('/rest/api/3/role')
    if (data) list.value = data
    else failed.value = 'error.title'
  } catch {
    failed.value = 'error.title'
  }
}
onMounted(load)

async function start(id?: number, remove = false) {
  if (busy.value) return
  let role: RoleDetails = { id: 0, name: '', description: '', admin: false, default: false, version: 1, members: 0, schemes: 0 }
  if (id) {
    busy.value = true
    try {
      const { data, response } = await api.GET(detailsPath, { params: { path: { id } } })
      if (!data) {
        failed.value = response.status === 404 ? 'roles.missing' : 'error.title'
        return
      }
      role = data
    } catch {
      failed.value = 'error.title'
      return
    } finally {
      busy.value = false
    }
  }
  original.value = role
  removing.value = remove
  name.value = role.name
  description.value = role.description
  makeDefault.value = role.default
  error.value = nameError.value = flows.value = trash.value = swap.value = ''
  open.value = true
}

function workflowNames(problem: unknown) {
  const message = (problem as Schemas['ErrorCollection'] | undefined)?.errorMessages?.[0]
  return message?.match(/^First remove the role from the moves of these workflows: (.*)\.$/s)?.[1] ?? ''
}

function failure(status: number) {
  return status === 409 ? 'roles.conflict' : status === 404 ? 'roles.missing' : 'issue.saveFailed'
}

async function save() {
  let role = original.value
  if (!role || busy.value) return
  error.value = nameError.value = flows.value = trash.value = ''
  const body = { name: name.value.trim(), description: description.value }
  if (removing.value && role.members && !swap.value) error.value = 'roles.choose'
  if (!removing.value) {
    if (!isName(body.name)) nameError.value = 'project.nameWrong'
  }
  if (error.value || nameError.value) return focusError('#role-form')
  busy.value = true
  try {
    if (!role.id) {
      const { data, response } = await api.POST('/rest/api/3/role', { body })
      if (!data?.id) {
        if (response.status === 409) nameError.value = 'roles.taken'
        else error.value = 'issue.saveFailed'
        return
      }
      // Keep this ID if the second request fails so Save can be retried.
      role = { ...role, ...body, id: data.id }
      original.value = role
      list.value?.push(data)
    }
    const path = { id: role.id }
    if (removing.value) {
      const { error: problem, response } = await api.DELETE('/rest/api/3/role/{id}', { params: { path, query: { swap: Number(swap.value) || undefined } } })
      if (!response.ok) {
        flows.value = workflowNames(problem)
        trash.value = trashed(problem)
        if (!trash.value) error.value = flows.value ? 'roles.inWorkflow' : failure(response.status)
        return
      }
      list.value = list.value?.filter(r => r.id !== path.id)
    } else {
      const { data, error: problem, response } = await api.PUT(detailsPath, { params: { path }, body: {
        ...body, version: role.version,
        ...(makeDefault.value && !role.default && { default: true as const }),
      } })
      if (!data) {
        if (problem?.errors?.name) nameError.value = 'roles.taken'
        else error.value = failure(response.status)
        return
      }
      list.value = list.value?.map(r => r.id === path.id ? data : data.default ? { ...r, default: false } : r)
    }
    open.value = false
    void catchFocus(() => document.querySelector('main h1'))
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
    if (nameError.value) void focusError('#role-form')
  }
}
</script>

<template>
  <PageHeader :title="t('roles.title')">
    <AppButton v-if="list && !failed" @click="start()">{{ t('roles.add') }}</AppButton>
  </PageHeader>
  <p class="max-w-prose">{{ t('roles.noPermissions') }}</p>
  <RouterLink class="mb-4 inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/permissions">{{ t('schemes.title') }}</RouterLink>
  <EmptyState v-if="failed" :title="t(failed)" :text="t('error.text')">
    <AppButton @click="load">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <LoadingSpinner v-else-if="!list" />
  <EmptyState v-else-if="!list.length" :title="t('roles.empty')" />
  <ul v-else class="max-w-3xl">
    <li v-for="r in list" :key="r.id" class="flex flex-wrap items-center gap-2 border-t border-hair py-3 wrap-anywhere">
      <div class="min-w-0 grow basis-64">
        <bdi :id="`role-${r.id}`" class="font-bold">{{ label(r) }}</bdi>
        <span v-if="r.default"> · {{ t('roles.default') }}</span>
        <p v-if="r.description" class="whitespace-pre-line" dir="auto">{{ r.description }}</p>
      </div>
      <AppButton :aria-describedby="`role-${r.id}`" @click="start(r.id)">{{ t('roles.edit') }}</AppButton>
      <AppButton v-if="!r.admin && !r.default" :aria-describedby="`role-${r.id}`" @click="start(r.id, true)">{{ t('action.delete') }}</AppButton>
    </li>
  </ul>
  <LoadingSpinner v-if="busy && !open" />
  <AppDialog v-model:open="open" :dirty="dirty" :title="t(removing ? 'roles.delete' : original?.id ? 'roles.edit' : 'roles.add')">
    <form v-if="original" id="role-form" class="wrap-anywhere" @submit.prevent="save">
      <fieldset :disabled="busy" class="min-w-0">
        <template v-if="removing">
          <p class="mb-3"><bdi class="font-bold">{{ label(original) }}</bdi> · {{ t('roles.count', { count: original.members }) }}</p>
          <p v-if="original.schemes" class="mb-3">{{ t('schemes.loses', { count: original.schemes }) }}</p>
          <p class="mb-3">{{ t('comment.deleteReaders') }}</p>
          <FormField v-if="original.members" :label="t('roles.replace')" :error="error === 'roles.choose' ? t(error) : ''">
            <SelectInput v-model="swap" dir="auto" :options="replacements" />
          </FormField>
        </template>
        <template v-else>
          <FormField :label="t('project.name')" :error="nameError && t(nameError)">
            <TextInput v-model="name" dir="auto" />
          </FormField>
          <FormField :label="t('issue.description')"><TextArea v-model="description" /></FormField>
          <CheckBox v-model="makeDefault" :disabled="original.default" :label="t('roles.default')" />
        </template>
      </fieldset>
      <TrashNotice :projects="trash" />
    </form>
    <template #footer="{ close }">
      <p role="alert" class="grow font-bold text-accent wrap-anywhere">{{ error && error !== 'roles.choose' ? t(error) : '' }} <bdi>{{ flows }}</bdi></p>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="role-form" :variant="removing ? 'danger' : 'primary'">{{ t(removing ? 'action.delete' : 'action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
