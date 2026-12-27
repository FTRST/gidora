<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { focusError } from '../app/focus'
import { isolate } from '../permissions/schemes'
import JqlInput from '../search/JqlInput.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import ActionEditor from '../workflows/ActionEditor.vue'
import type { ActionNames } from '../workflows/actions'
import ActionList from './ActionList.vue'
import { all, differing, draftOf, events, maxRules, message, one, rebase, useRuleNames, useRuleState, week, type Schedule, type Change, type Draft, type Field, type Rule } from './rules'
import RuleSchedule from './RuleSchedule.vue'
import ServerText from './ServerText.vue'

// Adds a rule, which starts turned off, or changes one.
const props = defineProps<{ project: string; rule?: Rule }>()
const emit = defineEmits<{ saved: [rule: Rule, names?: ActionNames] }>()
const open = defineModel<boolean>('open', { required: true })
const { t, n } = useI18n()
const session = useSessionStore()
const { formatClock, formatWeekday } = useDates()
const times = computed(() => Array.from({ length: 96 }, (_, i) => {
  const value = String(Math.floor(i / 4)).padStart(2, '0') + ':' + ['00', '15', '30', '45'][i % 4]
  return { value, label: formatClock(value) }
}))
const zones = computed(() => [...new Set(['UTC', draft.value.schedule?.timeZone ?? 'UTC', ...Intl.supportedValuesOf('timeZone')])]
  .sort().map((value) => ({ value, label: value })))
const readNames = useRuleNames()
const { mine } = useRuleState()

/** The rule as this person has seen it. After someone else saved, it is theirs. */
const seen = shallowRef<Rule>()
const draft = ref<Draft>(draftOf())
/** Confirms an empty condition in place of a hidden one. */
const everyIssue = ref(false)
const names = ref<ActionNames>()
const namesFailed = ref(false)
const acting = ref(false)
const editor = useTemplateRef('editor')
const problem = useTemplateRef<HTMLElement>('problem')
const opened = ref(0)
const errors = ref<Partial<Record<Field | 'timeZone' | 'days' | 'time', string>>>({})
/** What the server says about the actions, in English. */
const refused = ref('')
const error = ref('')
/** What someone else saved where this person changed something too. */
const theirs = ref<Field[]>()
let busy = false

const hidden = computed(() => !!seen.value?.jqlHidden)
const changed = computed(() => differing(draftOf(seen.value), draft.value))
const dirty = computed(() => changed.value.length > 0 || acting.value || everyIssue.value)
const eventName = (event: string) => t(message('event', event))

let latest = 0
async function loadNames() {
  const attempt = ++latest
  namesFailed.value = false
  try {
    const found = await readNames(props.project, [...draft.value.actions, ...seen.value?.actions ?? []])
    if (attempt === latest) names.value = found
  } catch {
    if (attempt === latest) namesFailed.value = true
  }
}

watch(open, (now) => {
  latest++
  if (!now) return
  seen.value = props.rule
  draft.value = draftOf(props.rule)
  names.value = theirs.value = undefined
  everyIssue.value = acting.value = false
  errors.value = {}
  refused.value = error.value = ''
  opened.value++
  void loadNames()
})

function chooseEvent(event: string) {
  draft.value.event = event as Draft['event']
  draft.value.schedule = event === 'scheduled' ? { days: [...week], time: '09:00', timeZone: session.user?.timeZone || 'UTC' } : undefined
  errors.value = {}
}

function setDay(day: Schedule['days'][number], on: boolean) {
  const schedule = draft.value.schedule!
  schedule.days = week.filter((d) => d === day ? on : schedule.days.includes(d))
  if (schedule.days.length) errors.value.days = undefined
}

function check() {
  const { name, event, jql, actions } = draft.value
  const text = name.trim()
  return {
    ...((!text || [...text].length > 100) && { name: t('tokens.nameError') }),
    ...(!event && { event: t('automation.chooseEvent') }),
    ...(draft.value.schedule && !draft.value.schedule.days.length && { days: t('schedule.noDays') }),
    ...(event === 'scheduled' && !jql.trim() && { jql: t('automation.requireQuery') }),
    ...(event !== 'scheduled' && hidden.value && !jql.trim() && !everyIssue.value && { jql: t('automation.conditionMissing') }),
    ...(!actions.length && { actions: t('automation.actionMissing') }),
  }
}

async function showProblem() {
  await nextTick()
  problem.value?.focus()
}
async function focusWrong() {
  if (errors.value.name || errors.value.event || errors.value.days || errors.value.timeZone || errors.value.time || errors.value.jql) return focusError('#rule-form')
  await showProblem()
}

/** Someone else saved the rule. Goes on from what they saved and keeps what was entered here. */
async function catchUp(before: Rule) {
  const { data, response } = await api.GET(one, { params: { path: { projectIdOrKey: props.project, id: before.id } } })
  if (response.status === 404) error.value = 'automation.gone'
  else if (!data) error.value = 'issue.saveFailed'
  else {
    const [old, now] = [draftOf(before), draftOf(data)]
    const own = differing(old, draft.value)
    const other = differing(now, draft.value)
    theirs.value = differing(old, now).filter((f) => own.includes(f) && other.includes(f))
    draft.value = rebase(old, draft.value, now)
    seen.value = data
    void loadNames()
  }
  await showProblem()
}

async function submit() {
  if (busy) return
  errors.value = check()
  refused.value = error.value = ''
  if (editor.value?.unfinished()) return focusError('#rule-form')
  if (Object.keys(errors.value).length) return focusWrong()
  const rule = seen.value
  if (rule && mine(rule) && !changed.value.length) {
    open.value = false
    return
  }
  const { event, ...rest } = draft.value
  const whole = { ...rest, event: event as Rule['event'], actions: rest.actions as Rule['actions'] }
  busy = true
  const attempt = opened.value
  try {
    const change: Change = Object.fromEntries(changed.value.map((f) => [f, whole[f]]))
    if (change.event === 'scheduled') change.schedule = whole.schedule
    // Left out, the hidden condition would stay, and the server refuses that.
    if (hidden.value) change.jql = whole.jql
    const { data, response, error: reason } = rule
      ? await api.PUT(one, { params: { path: { projectIdOrKey: props.project, id: rule.id } }, body: { version: rule.version, ...change } })
      : await api.POST(all, { params: { path: { projectIdOrKey: props.project } }, body: { ...whole, active: false } })
    if (data) {
      emit('saved', data, names.value)
      if (attempt === opened.value) open.value = false
      return
    }
    if (attempt !== opened.value) return // It was closed and opened again.
    if (rule && response.status === 409) return await catchUp(rule)
    const wrong = (reason as Schemas['ErrorCollection'] | undefined)?.errors ?? {}
    if (wrong.name) errors.value.name = t('tokens.nameError')
    if (wrong.days) errors.value.days = t('schedule.noDays')
    if (wrong.timeZone) errors.value.timeZone = t('schedule.zoneUnknown')
    if (wrong.time) errors.value.time = t('automation.chooseTime')
    if (wrong.event || wrong.schedule) errors.value.event = t('automation.chooseEvent')
    // Only the server knows what is wrong with a query, as on the search page.
    if (wrong.jql) errors.value.jql = wrong.jql
    refused.value = wrong.actions ?? ''
    if (!Object.keys(wrong).length) error.value = response.status === 409 ? 'automation.projectFull' : [403, 404].includes(response.status) ? 'automation.gone' : 'issue.saveFailed'
    await focusWrong()
  } catch {
    if (attempt === opened.value) error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <AppDialog v-model:open="open" :title="t(rule ? 'automation.edit' : 'automation.add')" :dirty="dirty" wide>
    <form v-if="open" id="rule-form" class="wrap-anywhere" novalidate @submit.prevent="submit">
      <!-- Also read out when it changes, because someone else saved the rule. -->
      <div role="status" class="mb-4 border-s-4 border-accent ps-3">
        <p>{{ !seen || mine(seen) ? t('automation.yours') : t('automation.takesOver', { name: isolate(seen.person.displayName) }) }}</p>
        <p v-if="!seen">{{ t('automation.startsOff') }}</p>
        <p v-else-if="seen.active">{{ t('automation.isOn') }}</p>
      </div>
      <div ref="problem" tabindex="-1">
        <div role="alert">
          <p v-if="theirs" class="font-bold text-accent">{{ t('automation.conflict') }}</p>
          <p v-if="errors.actions" class="font-bold text-accent">{{ errors.actions }}</p>
          <p v-if="error" class="font-bold text-accent">{{ t(error, { max: n(maxRules) }, maxRules) }}</p>
          <ServerText :text="refused" class="font-bold text-accent" />
        </div>
        <template v-if="theirs?.length && seen">
          <p class="mt-2">{{ t('automation.theirs') }}</p>
          <dl class="mb-4">
            <div v-if="theirs.includes('name')"><dt class="font-bold">{{ t('project.name') }}</dt><dd><bdi>{{ seen.name }}</bdi></dd></div>
            <div v-if="theirs.includes('event')"><dt class="font-bold">{{ t('automation.when') }}</dt><dd>{{ eventName(seen.event) }} <RuleSchedule :rule="seen" /></dd></div>
            <div v-if="theirs.includes('jql')">
              <dt class="font-bold">{{ t('automation.condition') }}</dt>
              <dd><template v-if="hidden">{{ t('automation.hidden') }}</template><bdi v-else-if="seen.jql" dir="ltr">{{ seen.jql }}</bdi><template v-else>{{ t('automation.everyIssue') }}</template></dd>
            </div>
            <div v-if="theirs.includes('actions') && names"><dt class="font-bold">{{ t('automation.actions') }}</dt><dd><ActionList :actions="seen.actions" :names="names" /></dd></div>
          </dl>
        </template>
      </div>
      <FormField :label="t('project.name') + ' *'" :error="errors.name"><TextInput v-model="draft.name" dir="auto" autocomplete="off" /></FormField>
      <FormField :label="t('automation.when') + ' *'" :error="errors.event">
        <SelectInput :model-value="draft.event" :options="[{ value: '', label: t('automation.chooseEvent') }, ...events.map((e) => ({ value: e, label: eventName(e) }))]" @update:model-value="chooseEvent" />
      </FormField>
      <template v-if="draft.schedule">
        <fieldset class="mb-4 min-w-0" tabindex="-1" :aria-invalid="!!errors.days" :aria-describedby="errors.days ? 'rule-days-error' : undefined">
          <legend class="font-bold">{{ t('automation.days') }} *</legend>
          <div class="flex flex-wrap gap-x-6">
            <CheckBox v-for="(day, i) in week" :key="day" :model-value="draft.schedule.days.includes(day)" :label="formatWeekday(i)" @update:model-value="setDay(day, $event)" />
          </div>
          <p id="rule-days-error" role="alert" class="text-sm font-bold text-accent">{{ errors.days }}</p>
        </fieldset>
        <FormField :label="t('automation.clock') + ' *'" :error="errors.time"><SelectInput v-model="draft.schedule.time" :options="times" /></FormField>
        <FormField :label="t('schedule.zone') + ' *'" :error="errors.timeZone" :hint="t('automation.zoneHint')">
          <SelectInput v-model="draft.schedule.timeZone" :options="zones" />
        </FormField>
      </template>
      <p v-if="hidden" class="mb-2">{{ t('automation.hiddenEdit') }}</p>
      <FormField :label="t('search.jql') + (draft.schedule ? ' *' : '')" :hint="t(draft.schedule ? 'automation.scheduleHint' : 'automation.jqlHint')" :error="errors.jql"><JqlInput v-model="draft.jql" /></FormField>
      <CheckBox v-if="hidden && !draft.schedule" v-model="everyIssue" :label="t('automation.allowEvery')" />
      <ActionEditor v-if="names" ref="editor" :key="opened" v-model="draft.actions" v-model:busy="acting" :names="names" />
      <div v-else-if="namesFailed" role="alert">
        <p>{{ t('automation.choicesFailed') }}</p>
        <AppButton @click="loadNames">{{ t('error.retry') }}</AppButton>
      </div>
      <LoadingSpinner v-else />
    </form>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="rule-form" variant="primary">{{ t('action.save') }}</AppButton>
    </template>
  </AppDialog>
</template>
