<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'
import ManagedBy from './ManagedBy.vue'
import { groupsProvider } from './provider'

type Group = Schemas['ManagedGroup']
type Action = 'groups.add' | 'groups.rename' | 'groups.delete'
const { t } = useI18n()
const router = useRouter()
const list = ref<Group[]>()
const provider = ref('')
const failed = ref(false)
const open = ref(false)
const action = ref<Action>('groups.add')
const chosen = ref<Group>()
const name = ref('')
const nameError = ref('')
const error = ref('')
const flows = ref('')
const busy = ref(false)

async function load() {
  failed.value = false
  try {
    const [{ data }, { name }] = await Promise.all([api.GET('/rest/gidora/1/group'), groupsProvider()])
    provider.value = name
    list.value = data
    failed.value = !data
  } catch {
    failed.value = true
  }
}
onMounted(load)

function start(kind: Action, group?: Group) {
  if (busy.value) return
  action.value = kind
  chosen.value = group
  name.value = group?.name ?? ''
  nameError.value = error.value = flows.value = ''
  open.value = true
}

function workflowNames(problem: unknown) {
  const message = (problem as Schemas['ErrorCollection'] | undefined)?.errorMessages?.[0]
  return message?.match(/^First remove the group from the moves of these workflows: (.*)\.$/s)?.[1] ?? ''
}

async function save() {
  if (busy.value) return
  const wanted = name.value.trim()
  const groupId = chosen.value?.groupId ?? ''
  nameError.value = error.value = flows.value = ''
  if (!wanted || [...wanted].length > 255) {
    nameError.value = 'groups.nameWrong'
    return focusError('#group')
  }
  busy.value = true
  try {
    if (action.value === 'groups.add') {
      const { data, response } = await api.POST('/rest/api/3/group', { body: { name: wanted } })
      if (data?.groupId) {
        open.value = false
        return await router.push(`/people/groups/${data.groupId}`)
      }
      if (response.status === 400) nameError.value = 'groups.taken'
      else error.value = 'issue.saveFailed'
    } else {
      const { error: problem, response } = action.value === 'groups.delete'
        ? await api.DELETE('/rest/api/3/group', { params: { query: { groupId } } })
        : await api.PUT('/rest/gidora/1/group/{groupId}', { params: { path: { groupId } }, body: { name: wanted } })
      if (response.ok) {
        open.value = false
        await load()
        void catchFocus(() => document.querySelector('main h1'))
      } else if (response.status === 400 && action.value === 'groups.rename') nameError.value = 'groups.taken'
      else {
        flows.value = workflowNames(problem)
        error.value = flows.value ? 'groups.inWorkflow' : response.status === 404 ? 'groups.missing' : 'issue.saveFailed'
      }
    }
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
  if (nameError.value) void focusError('#group')
}
</script>

<template>
  <PageHeader :title="t('groups.title')">
    <AppButton v-if="list && !failed" @click="start('groups.add')">{{ t('groups.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!list" />
  <template v-else>
    <p class="mb-4 max-w-prose">{{ t('groups.about') }}</p>
    <ul class="max-w-3xl">
      <li v-for="g in list" :key="g.groupId" class="flex flex-wrap items-center gap-2 border-t border-hair py-3 wrap-anywhere">
        <div class="min-w-0 grow basis-64">
          <RouterLink :id="`group-${g.groupId}`" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/people/groups/${g.groupId}`"><bdi>{{ g.name }}</bdi></RouterLink>
          <p>{{ t('groups.count', { members: g.members, projects: g.projects }) }}</p>
          <p v-if="g.builtIn" class="text-muted">{{ t('groups.builtIn') }}</p>
          <ManagedBy v-if="g.managed" class="text-muted" :provider="provider" />
        </div>
        <template v-if="!g.builtIn">
          <AppButton :aria-describedby="`group-${g.groupId}`" @click="start('groups.rename', g)">{{ t('groups.rename') }}</AppButton>
          <AppButton :aria-describedby="`group-${g.groupId}`" @click="start('groups.delete', g)">{{ t('action.delete') }}</AppButton>
        </template>
      </li>
    </ul>
  </template>
  <AppDialog v-model:open="open" :title="t(action)" :dirty="action !== 'groups.delete' && name !== (chosen?.name ?? '')">
    <form id="group" novalidate @submit.prevent="save">
      <template v-if="action === 'groups.delete'">
        <p class="mb-3 wrap-anywhere"><bdi class="font-bold">{{ chosen?.name }}</bdi></p>
        <p>{{ t('groups.deleteText', { projects: chosen?.projects }) }}</p>
        <p v-if="chosen?.schemes">{{ t('schemes.loses', { count: chosen.schemes }) }}</p>
        <p class="mt-3">{{ t('comment.deleteReaders') }}</p>
      </template>
      <FormField v-else :label="t('project.name')" :error="nameError && t(nameError)"><TextInput v-model="name" dir="auto" autocomplete="off" /></FormField>
      <p role="alert" class="text-accent wrap-anywhere">{{ error && t(error) }} <bdi>{{ flows }}</bdi></p>
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="group" :variant="action === 'groups.delete' ? 'danger' : 'primary'">{{ t(action) }}</AppButton>
    </template>
  </AppDialog>
</template>
