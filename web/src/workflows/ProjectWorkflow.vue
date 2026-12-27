<script setup lang="ts">
import Schemes from './Schemes.vue'
import { computed, onMounted, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SearchInput from '../ui/SearchInput.vue'
import { unchosen } from '../ui/search'
import { assignment, definitions, readAssignment } from './catalog'
import { migrations, missingNames, type Flow } from './graph'
import Replacements from './Replacements.vue'

const props = defineProps<{ project: string; fixed?: boolean }>()
const emit = defineEmits<{ missing: [] }>()
const { t } = useI18n()
const session = useSessionStore()
const current = ref<Awaited<ReturnType<typeof readAssignment>>>()
const failed = ref(false)
const open = ref(false)
const flows = ref<Flow[]>([])
const selected = ref('')
const attempted = ref(false)
const targets = ref<Record<string, string>>({})
const next = computed(() => flows.value.find(f => f.id === selected.value))
const removed = computed(() => flows.value.find(f => f.id === current.value?.id)?.statuses.filter(s => !next.value?.statuses.some(x => x.id === s.id)) ?? [])
const busy = ref(false)
const error = ref('')
const names = ref('')
const conflict = ref(false)
const reloadButton = useTemplateRef('reloadButton')

async function load(edit = false) {
  if (busy.value) return
  busy.value = true
  failed.value = false
  try {
    current.value = await readAssignment(props.project)
    if (!current.value) return emit('missing')
    if (edit) {
      flows.value = await definitions()
      if (!flows.value.some(f => f.id === current.value?.id)) throw new Error()
      selected.value = current.value.id
      conflict.value = false
      error.value = names.value = ''
      open.value = true
    }
  } catch {
    if (open.value) error.value = t('error.text')
    else failed.value = true
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
watch(selected, () => {
  targets.value = {}
  attempted.value = false
  error.value = names.value = ''
})

async function reload() {
  await load(true)
  void catchFocus(() => document.querySelector<HTMLElement>('dialog[open] [role=combobox]'))
}

async function save() {
  if (busy.value || !next.value || conflict.value || unchosen('dialog[open]')) return
  if (next.value.id === current.value?.id) {
    open.value = false
    return
  }
  attempted.value = true
  if (removed.value.some(s => !targets.value[s.id])) return focusError('dialog[open]')
  const { id, name } = next.value
  busy.value = true
  names.value = error.value = ''
  try {
    const { response, error: reason } = await api.PUT(assignment, {
      params: { path: { projectIdOrKey: props.project } },
      body: { workflowId: id, seenWorkflowId: current.value?.id, statusMappings: migrations(removed.value, targets.value) },
    })
    if (response.ok) {
      current.value = { id, name, types: {}, schemeId: undefined }
      open.value = false
      return
    }
    if (response.status === 409) {
      conflict.value = true
      void catchFocus(() => reloadButton.value?.$el)
      return
    }
    if (response.status === 404) {
      current.value = await readAssignment(props.project)
      if (!current.value) return emit('missing')
    }
    names.value = missingNames(reason) ?? ''
  } catch {
    // Keep the choices for a retry.
  } finally {
    busy.value = false
  }
  error.value = t(names.value ? 'workflow.missing' : 'issue.saveFailed')
}
</script>

<template>
  <section class="min-w-0 wrap-anywhere">
    <h2 class="text-lg">{{ t('workflow.one') }}</h2>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load()">{{ t('error.retry') }}</AppButton></EmptyState>
    <template v-else-if="current">
      <p v-if="Object.keys(current.types).length">{{ t('workflow.schemes') }}</p>
      <p v-else class="mb-2"><bdi>{{ current.name }}</bdi></p>
      <Schemes v-if="session.administrator && !fixed" :project="project" @saved="load()" />
      <AppButton v-if="session.administrator && !fixed && !Object.keys(current.types).length" class="mt-2" @click="load(true)">{{ t('workflow.change') }}</AppButton>
    </template>
    <LoadingSpinner v-if="busy && !open" />
    <AppDialog v-model:open="open" :title="t('workflow.change')" :dirty="selected !== current?.id">
      <FormField :label="t('workflow.one')">
        <SearchInput v-model="selected" :disabled="busy" :options="flows.map(f => ({ value: f.id, label: f.name }))" />
      </FormField>
      <Replacements v-if="next" :inert="busy" v-model="targets" :removed="removed" :choices="next.statuses" :attempted="attempted" />
      <p v-if="conflict" role="alert" class="text-accent">{{ t('workflow.assignConflict') }}</p>
      <p role="alert" class="text-accent">{{ error }} <bdi>{{ names }}</bdi></p>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton v-if="conflict" ref="reloadButton" @click="reload">{{ t('workflow.reload') }}</AppButton>
        <AppButton v-else variant="primary" @click="save">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
