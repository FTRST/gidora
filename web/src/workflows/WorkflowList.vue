<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { useDates } from '../app/dates'
import { focusError } from '../app/focus'
import { useNames } from '../issues/names'
import { trashed } from '../projects/trash'
import TrashNotice from '../projects/TrashNotice.vue'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import PageHeader from '../ui/PageHeader.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import { unchosen } from '../ui/search'
import TextInput from '../ui/TextInput.vue'
import type { Catalog } from './catalog'
import { definition, type Flow } from './graph'

const props = defineProps<{ catalog: Catalog }>()
const emit = defineEmits<{ reload: [] }>()
const { t } = useI18n()
const display = useNames()
const router = useRouter()
const { formatTime } = useDates()
const rows = computed(() => props.catalog.flows.map(flow => ({ flow, projects: props.catalog.usage.filter(p => p.flow === flow.id), draft: props.catalog.drafts.find(d => d.workflowId === flow.id) })))
const open = ref(false)
onBeforeUnmount(() => { open.value = false })
const deleting = ref<Flow>()
const name = ref('')
const copy = ref('')
const start = ref('')
const busy = ref(false)
const error = ref('')
const trash = ref('')
const nameError = ref('')
const sources = computed(() => [{ value: '', label: t('workflow.single') }, ...props.catalog.flows.map(f => ({ value: f.id, label: f.name }))])
const statuses = computed(() => props.catalog.choices.map(s => ({ value: s.id, label: display('status', s.name) })))

function show(flow?: Flow) {
  if (busy.value) return
  deleting.value = flow
  name.value = copy.value = trash.value = error.value = nameError.value = ''
  start.value = statuses.value[0]!.value
  open.value = true
}

async function submit() {
  if (busy.value || unchosen('dialog[open]')) return
  const value = name.value.trim()
  const source = props.catalog.flows.find(f => f.id === copy.value)
  error.value = trash.value = nameError.value = ''
  if (!deleting.value && (!value || [...value].length > 255 || props.catalog.flows.some(f => f.name.toLowerCase() === value.toLowerCase()))) {
    nameError.value = t('workflow.invalidName')
    return focusError('dialog[open]')
  }
  busy.value = true
  try {
    if (deleting.value) {
      const { error: problem, response } = await api.DELETE('/rest/api/3/workflow/{entityId}', { params: { path: { entityId: deleting.value.id } } })
      if (response.ok) {
        open.value = false
        emit('reload')
      } else if (!(trash.value = trashed(problem))) error.value = t(response.status === 409 ? 'workflow.inUse' : 'issue.saveFailed')
      return
    }
    const graph = source ? definition(source) : {
      statuses: [{ statusReference: start.value, properties: {} }],
      transitions: [{ id: '0', name: t('action.create'), type: 'INITIAL' as const, toStatusReference: start.value }],
    }
    const { data, response } = await api.POST('/rest/api/3/workflows/create', { body: { workflows: [{ name: value, ...graph }] } })
    const id = data?.workflows?.[0]?.id
    if (id) {
      if (!open.value) return emit('reload')
      open.value = false
      await router.push('/workflows/' + id)
    } else if (response.status === 400) {
      nameError.value = t('workflow.invalidName')
      void focusError('dialog[open]')
    } else error.value = t('issue.saveFailed')
  } catch {
    error.value = t('issue.saveFailed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <PageHeader :title="t('workflow.title')"><AppButton variant="primary" @click="show()">{{ t('workflow.add') }}</AppButton></PageHeader>
  <EmptyState v-if="!rows.length" :title="t('workflow.empty')" />
  <ul v-else class="max-w-3xl divide-y divide-hair wrap-anywhere">
    <li v-for="{ flow, projects, draft } in rows" :key="flow.id" class="py-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <RouterLink :id="flow.id" class="inline-flex min-h-11 min-w-0 items-center text-lg font-bold text-accent underline" :to="'/workflows/' + flow.id"><bdi>{{ flow.name }}</bdi></RouterLink>
        <AppButton v-if="!projects.length && flow.id !== '00000000-0000-4000-8000-000000000001'" :aria-describedby="flow.id" @click="show(flow)">{{ t('action.delete') }}</AppButton>
      </div>
      <p class="text-muted">{{ t('workflow.usage', { total: projects.length }) }}</p>
      <p v-if="draft"><RouterLink class="inline-flex min-h-11 items-center text-accent underline" :aria-describedby="flow.id" :to="`/workflows/${flow.id}/draft`">{{ t('draft.by', { person: `\u2068${draft.changedBy.displayName}\u2069`, time: formatTime(draft.changedAt) }) }}</RouterLink></p>
      <ul class="flex flex-wrap gap-x-4">
        <li v-for="p in projects" :key="p.key" class="min-w-0">
          <RouterLink class="inline-flex min-h-11 items-center text-accent underline" :to="'/projects/' + p.key"><bdi>{{ p.key }} · {{ p.name }}</bdi></RouterLink>
        </li>
      </ul>
    </li>
  </ul>
  <AppDialog v-model:open="open" :dirty="!deleting && !!(name || copy || start !== statuses[0]?.value)" :title="t(deleting ? 'workflow.delete' : 'workflow.add')">
    <template v-if="deleting">
      <p class="wrap-anywhere"><bdi>{{ deleting.name }}</bdi></p>
      <p v-if="catalog.drafts.some(d => d.workflowId === deleting?.id)">{{ t('draft.goesToo') }}</p>
    </template>
    <template v-else>
      <FormField :label="t('workflow.name')" :error="nameError"><TextInput v-model="name" :disabled="busy" dir="auto" /></FormField>
      <FormField :label="t('workflow.copy')"><SearchInput v-model="copy" :disabled="busy" :options="sources" /></FormField>
      <FormField v-if="!copy" :label="t('workflow.start')"><SelectInput v-model="start" :disabled="busy" dir="auto" :options="statuses" /></FormField>
    </template>
    <p role="alert" class="font-bold text-accent">{{ error }}</p>
    <TrashNotice :projects="trash" />
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton :variant="deleting ? 'danger' : 'primary'" @click="submit">{{ t(deleting ? 'action.delete' : 'action.create') }}</AppButton>
    </template>
  </AppDialog>
</template>
