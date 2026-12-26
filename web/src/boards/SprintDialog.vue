<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'
import { endOf, sprintActions, startOf, suggestedEnd, toDay, type Sprint, type SprintAction } from './sprints'

// Every action on a sprint. `sprints` are the active and future ones, and
// `withoutFinished` says whether the backlog leaves out finished issues.
const props = defineProps<{ action: SprintAction; sprint?: Sprint; sprints: Sprint[]; project: string; boardId: number; first: boolean; withoutFinished: boolean }>()
const emit = defineEmits<{ done: [action: SprintAction, sprint: { id: number; name: string; goal: string }] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const form = useId()

type Draft = { name: string; goal: string; start: string; end: string; moveTo: string; leaveOut: boolean }
const blank: Draft = { name: '', goal: '', start: '', end: '', moveTo: '', leaveOut: false }
const draft = ref({ ...blank })
const initial = ref({ ...blank })
const errors = ref<Partial<Record<keyof Draft, string>>>({})
const failure = ref('')
const saving = ref(false)
const counts = ref<Schemas['SprintCounts']>()
const countsFailed = ref(false)

const editing = computed(() => props.action === 'create' || props.action === 'edit')
const closed = computed(() => props.sprint?.state === 'closed')
const blocked = computed(() => props.action === 'start' && props.sprints.some((s) => s.state === 'active'))
const dirty = computed(() => (Object.keys(blank) as (keyof Draft)[]).some((key) => draft.value[key] !== initial.value[key]))
const ready = computed(() => !blocked.value && (props.action !== 'complete' || !!counts.value))
const destinations = computed(() => [
  { value: '', label: t('nav.backlog') },
  ...props.sprints.filter((s) => s.state === 'future').map((s) => ({ value: String(s.id), label: s.name })),
])
const submitLabel = computed(() => t({ create: 'action.create', edit: 'action.save', start: 'sprint.start', complete: 'sprint.complete', delete: 'action.delete' }[props.action]))

watch(open, (now) => {
  if (!now) return
  const s = props.sprint
  initial.value = {
    ...blank, name: s?.name ?? '', goal: s?.goal ?? '', start: toDay(s?.startDate),
    end: props.action === 'start' ? suggestedEnd(s?.endDate) : toDay(s?.endDate), leaveOut: props.withoutFinished,
  }
  draft.value = { ...initial.value }
  errors.value = {}
  failure.value = ''
  counts.value = undefined
  if (props.action === 'complete') void count()
}, { immediate: true })

async function count() {
  countsFailed.value = false
  const sprintId = props.sprint!.id
  try {
    const { data } = await api.GET('/rest/gidora/1/sprint/{sprintId}/counts', { params: { path: { sprintId } } })
    if (!data) throw new Error()
    counts.value = data
  } catch {
    counts.value = undefined
    countsFailed.value = true
  }
}

function check() {
  const { name, goal, start, end } = draft.value
  const found: typeof errors.value = {}
  if (editing.value) {
    if (!name.trim() || [...name.trim()].length > 255) found.name = t('sprint.nameInvalid')
    if ([...goal.trim()].length > 1000) found.goal = t('sprint.goalInvalid')
    if (props.sprint?.state === 'active' && !start) found.start = t('sprint.dateMissing')
  }
  // The dates of a closed sprint are fixed, and the form doesn't have them.
  if (!closed.value) {
    if (!end && (props.action === 'start' || props.sprint?.state === 'active')) found.end = t('sprint.dateMissing')
    else if (end && (props.action === 'start' ? new Date(endOf(end)) <= new Date() : start > end)) found.end = t('sprint.datesInvalid')
  }
  errors.value = found
  return !Object.keys(found).length
}

// Only what changed: the server keeps the exact times of the other fields.
function changes() {
  const { name, goal, start, end } = draft.value
  const was = initial.value
  return {
    ...(name !== was.name && { name: name.trim() }),
    ...(goal !== was.goal && { goal: goal.trim() }),
    ...(start !== was.start && { startDate: start && startOf(start) }),
    ...(end !== was.end && { endDate: end && endOf(end) }),
  }
}

async function send(): Promise<{ response: Response; data?: unknown }> {
  if (props.action === 'create') {
    if (props.first) {
      // It has no effect without a sprint, so it does no harm if creating one fails.
      const saved = await api.PUT('/rest/gidora/1/project/{projectIdOrKey}/backlog-settings', { params: { path: { projectIdOrKey: props.project } }, body: { withoutFinished: draft.value.leaveOut } })
      if (!saved.response.ok) return saved
    }
    return api.POST('/rest/agile/1.0/sprint', { body: { ...changes(), name: draft.value.name.trim(), originBoardId: props.boardId } })
  }
  const params = { path: { sprintId: props.sprint!.id } }
  if (props.action === 'delete') return api.DELETE('/rest/agile/1.0/sprint/{sprintId}', { params })
  if (props.action === 'complete') {
    const moveTo = draft.value.moveTo ? Number(draft.value.moveTo) : null
    return api.POST('/rest/gidora/1/sprint/{sprintId}/complete', { params, body: { ...counts.value!, moveTo } })
  }
  const body = props.action === 'start' ? { state: 'active', startDate: new Date().toISOString(), endDate: endOf(draft.value.end) } : changes()
  return api.POST('/rest/agile/1.0/sprint/{sprintId}', { params, body })
}

async function submit() {
  if (saving.value || !ready.value) return
  failure.value = ''
  if ((editing.value || props.action === 'start') && !check()) return focusError(document.getElementById(form))
  saving.value = true
  try {
    const { response, data } = await send()
    if (response.ok) {
      const { name, goal } = editing.value ? draft.value : props.sprint!
      open.value = false
      emit('done', props.action, { id: props.sprint?.id ?? (data as Sprint).id, name: name.trim(), goal: goal.trim() })
    } else if (response.status === 409 && props.action === 'complete') {
      failure.value = t('sprint.changed')
      await count()
    } else failure.value = t(response.status === 403 ? 'sprint.denied' : response.status < 500 ? 'sprint.failed' : 'error.text')
  } catch {
    failure.value = t('error.text')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(sprintActions[action].label)" :dirty="dirty">
    <p v-if="sprint && !editing" class="mb-3 font-bold wrap-anywhere"><bdi>{{ sprint.name }}</bdi></p>
    <p v-if="blocked" class="max-w-prose">{{ t('sprint.blocked') }}</p>
    <form v-else :id="form" novalidate @submit.prevent="submit">
      <template v-if="editing">
        <p v-if="action === 'create' && first" class="mb-4 max-w-prose border-s-4 border-rule ps-3">{{ t('sprint.first') }}</p>
        <FormField :label="t('sprint.name')" :error="errors.name"><TextInput v-model="draft.name" dir="auto" autocomplete="off" /></FormField>
        <FormField :label="t('sprint.goal')" :error="errors.goal"><TextArea v-model="draft.goal" /></FormField>
        <FormRow v-if="!closed">
          <FormField :label="t('sprint.starts')" :error="errors.start"><TextInput v-model="draft.start" type="date" /></FormField>
          <FormField :label="t('sprint.ends')" :error="errors.end"><TextInput v-model="draft.end" type="date" /></FormField>
        </FormRow>
        <CheckBox v-if="action === 'create' && first" v-model="draft.leaveOut" :label="t('backlog.leaveOut')" />
      </template>
      <template v-else-if="action === 'start'">
        <p class="mb-4 max-w-prose">{{ t('sprint.startsNow') }}</p>
        <FormField :label="t('sprint.ends')" :error="errors.end"><TextInput v-model="draft.end" type="date" /></FormField>
      </template>
      <p v-else-if="action === 'delete'" class="max-w-prose">{{ t(closed ? 'sprint.deleteClosedText' : 'sprint.deleteText') }} {{ !closed && withoutFinished ? t('sprint.deleteLeftOut') : '' }}</p>
      <template v-else>
        <EmptyState v-if="countsFailed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="count">{{ t('error.retry') }}</AppButton></EmptyState>
        <LoadingSpinner v-else-if="!counts" />
        <template v-else>
          <p class="font-bold">{{ t('sprint.counts', { ...counts }) }}</p>
          <p class="mb-4 max-w-prose">{{ t('sprint.finishedStay') }}</p>
          <FormField v-if="counts.unfinished" :label="t('sprint.moveTo')"><SelectInput v-model="draft.moveTo" :options="destinations" /></FormField>
        </template>
      </template>
    </form>
    <p role="alert" class="mt-3 font-bold text-accent">{{ failure }}</p>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t(blocked ? 'action.close' : 'action.cancel') }}</AppButton>
      <AppButton v-if="!blocked" type="submit" :form="form" :disabled="!ready || saving" :variant="action === 'delete' ? 'danger' : 'primary'">{{ submitLabel }}</AppButton>
    </template>
  </AppDialog>
</template>
