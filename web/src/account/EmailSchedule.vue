<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus, focusError } from '../app/focus'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'

type Schedule = Schemas['EmailSchedule']
type Day = Schemas['QuietHours']['days'][number]
const path = '/rest/gidora/1/email-schedule'
const week: Day[] = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday']
const { t, locale } = useI18n()
const { formatClock, formatWeekday } = useDates()
const session = useSessionStore()
const form = useTemplateRef<HTMLFormElement>('form')

const saved = ref<Schedule>()
const open = ref(false)
/** Keeps the times while the summary or the quiet hours are off. */
interface Draft { frequency: string; daily: string; quiet: boolean; from: string; to: string; days: Day[]; zone: string }
const draft = ref<Draft>()
let before = ''
const busy = ref(false)
const message = ref('')
const error = ref('')
const errors = ref<{ zone?: string; to?: string; days?: string }>({})

const toDraft = (s: Schedule): Draft => ({
  frequency: s.daily ? 'daily' : 'once', daily: s.daily ?? '08:00',
  quiet: !!s.quiet, from: s.quiet?.from ?? '20:00', to: s.quiet?.to ?? '08:00', days: s.quiet?.days ?? [...week], zone: s.timeZone,
})
const toSchedule = (d: Draft): Schedule => ({
  timeZone: d.zone,
  ...(d.frequency === 'daily' && { daily: d.daily }),
  ...(d.quiet && { quiet: { from: d.from, to: d.to, days: week.filter((day) => d.days.includes(day)) } }),
})
const text = (d: Draft) => JSON.stringify(toSchedule(d))
const dirty = computed(() => !!draft.value && text(draft.value) !== before)

const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const times = computed(() => Array.from({ length: 48 }, (_, i) => {
  const value = `${String(i >> 1).padStart(2, '0')}:${i % 2 ? '30' : '00'}`
  return { value, label: formatClock(value) }
}))
const readable = (zone: string) => zone.replaceAll('_', ' ')
const zones = ref<{ value: string; label: string }[]>([])

async function load() {
  message.value = ''
  try {
    const { data } = await api.GET(path)
    if (data) {
      saved.value = data
      return
    }
  } catch {
    // The same as a refusal.
  }
  message.value = 'error.text'
}
onMounted(load)

function start() {
  if (busy.value || !saved.value) return
  zones.value = [...new Set(['UTC', browserZone, saved.value.timeZone, ...Intl.supportedValuesOf('timeZone')])].sort()
    .map((value) => ({ value, label: readable(value) }))
  draft.value = toDraft(saved.value)
  before = text(draft.value)
  message.value = error.value = ''
  errors.value = {}
  open.value = true
}
const quietDays = (days: Day[]) => new Intl.ListFormat(locale.value).format(week.flatMap((day, i) => days.includes(day) ? [formatWeekday(i)] : []))

function setDay(day: Day, on: boolean) {
  if (draft.value) draft.value.days = week.filter((d) => d === day ? on : draft.value!.days.includes(d))
}

function useBrowserZone() {
  if (draft.value) draft.value.zone = browserZone
  // The button is gone now.
  void catchFocus(() => form.value?.querySelector<HTMLElement>('[data-zone] select'))
}

async function save() {
  if (busy.value || !draft.value) return
  error.value = ''
  errors.value = {}
  const d = draft.value
  if (d.quiet && d.from === d.to) errors.value.to = 'schedule.same'
  if (d.quiet && !d.days.length) errors.value.days = 'schedule.noDays'
  if (errors.value.to || errors.value.days) {
    await focusError(form.value)
    if (!errors.value.to) form.value?.querySelector<HTMLElement>('[data-days] input')?.focus()
    return
  }
  busy.value = true
  const body = toSchedule(d)
  try {
    const { response, error: refusal } = await api.PUT(path, { body })
    if (response.ok) {
      saved.value = body
      message.value = 'signIn.saved'
      open.value = false
    } else if ((refusal as Schemas['ErrorCollection'] | undefined)?.errors?.timeZone) errors.value.zone = 'schedule.zoneUnknown'
    else error.value = 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
  if (errors.value.zone) void focusError(form.value)
}
</script>

<template>
  <section class="min-w-0 wrap-anywhere">
    <h2 id="email-schedule-title" class="mb-3 text-lg">{{ t(session.email ? 'schedule.title' : 'schedule.quiet') }}</h2>
    <p class="mb-3">{{ t('schedule.about') }}</p>
    <template v-if="saved">
      <dl class="mb-3 grid gap-3">
        <div v-if="session.email"><dt class="font-bold">{{ t('schedule.frequency') }}</dt><dd>{{ t(saved.daily ? 'schedule.daily' : 'schedule.once') }}</dd></div>
        <div v-if="session.email && saved.daily"><dt class="font-bold">{{ t('schedule.time') }}</dt><dd>{{ formatClock(saved.daily) }}</dd></div>
        <div><dt class="font-bold">{{ t('schedule.quiet') }}</dt><dd>{{ t(saved.quiet ? 'webhook.state.on' : 'webhook.state.off') }}</dd></div>
        <template v-if="saved.quiet">
          <div><dt class="font-bold">{{ t('schedule.from') }}</dt><dd>{{ formatClock(saved.quiet.from) }}</dd></div>
          <div><dt class="font-bold">{{ t('schedule.to') }}</dt><dd>{{ formatClock(saved.quiet.to) }}<template v-if="saved.quiet.to < saved.quiet.from"> · {{ t('schedule.nextDay') }}</template></dd></div>
          <div><dt class="font-bold">{{ t('schedule.days') }}</dt><dd>{{ quietDays(saved.quiet.days) }}</dd></div>
        </template>
        <div><dt class="font-bold">{{ t('schedule.zone') }}</dt><dd><bdi>{{ readable(saved.timeZone) }}</bdi></dd></div>
      </dl>
      <AppButton aria-describedby="email-schedule-title" @click="start">{{ t('fields.editSettings') }}</AppButton>
    </template>
    <AppButton v-else-if="message" @click="load">{{ t('error.retry') }}</AppButton>
    <LoadingSpinner v-else />
    <p role="status" class="mt-2">{{ message && t(message) }}</p>
    <AppDialog v-model:open="open" :title="t(session.email ? 'schedule.title' : 'schedule.quiet')" :dirty="dirty">
      <form v-if="open && draft" id="email-schedule" ref="form" novalidate @submit.prevent="save">
        <FormRow v-if="session.email">
          <FormField :label="t('schedule.frequency')">
            <SelectInput v-model="draft.frequency" :options="[{ value: 'once', label: t('schedule.once') }, { value: 'daily', label: t('schedule.daily') }]" />
          </FormField>
          <FormField v-if="draft.frequency === 'daily'" :label="t('schedule.time')">
            <SelectInput v-model="draft.daily" :options="times" />
          </FormField>
        </FormRow>
        <CheckBox v-model="draft.quiet" :label="t('schedule.quiet')" :hint="t(session.email ? 'schedule.quietHint' : 'schedule.quietDevices')" />
        <p v-if="session.email && session.push" class="mb-4 text-sm text-muted">{{ t('schedule.quietDevices') }}</p>
        <template v-if="draft.quiet">
          <FormRow>
            <FormField :label="t('schedule.from')"><SelectInput v-model="draft.from" :options="times" /></FormField>
            <FormField :label="t('schedule.to')" :hint="draft.to < draft.from ? t('schedule.nextDay') : undefined" :error="errors.to && t(errors.to)">
              <SelectInput v-model="draft.to" :options="times" />
            </FormField>
          </FormRow>
          <fieldset data-days class="mb-4 min-w-0" :aria-describedby="errors.days ? 'quiet-days-error' : undefined">
            <legend class="font-bold">{{ t('schedule.days') }}</legend>
            <div class="flex flex-wrap gap-x-6">
              <CheckBox v-for="(day, i) in week" :key="day" :model-value="draft.days.includes(day)" :label="formatWeekday(i)" @update:model-value="setDay(day, $event)" />
            </div>
            <div role="alert"><p v-if="errors.days" id="quiet-days-error" class="text-sm font-bold text-accent">{{ t(errors.days) }}</p></div>
          </fieldset>
        </template>
        <div data-zone>
          <FormField :label="t('schedule.zone')" :hint="t(session.email ? 'schedule.zoneHint' : 'schedule.zoneQuiet')" :error="errors.zone && t(errors.zone)">
            <SelectInput v-model="draft.zone" :options="zones" />
          </FormField>
          <AppButton v-if="draft.zone !== browserZone" class="mb-4 max-w-full" @click="useBrowserZone">
            <i18n-t keypath="schedule.useZone" tag="span"><template #zone><bdi>{{ readable(browserZone) }}</bdi></template></i18n-t>
          </AppButton>
        </div>
        <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="email-schedule" variant="primary" :aria-busy="busy">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
