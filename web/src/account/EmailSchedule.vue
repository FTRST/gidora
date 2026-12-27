<script setup lang="ts">
import { computed, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useDates } from '../app/dates'
import { catchFocus, focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'

type Schedule = Schemas['EmailSchedule']
type Day = Schemas['QuietHours']['days'][number]
const path = '/rest/gidora/1/email-schedule'
const week: Day[] = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday']
const { t } = useI18n()
const { formatClock, formatWeekday } = useDates()
const session = useSessionStore()
const form = useTemplateRef<HTMLFormElement>('form')

/** Keeps the times while the summary or the quiet hours are off. */
interface Draft { frequency: string; daily: string; quiet: boolean; from: string; to: string; days: Day[]; zone: string }
const draft = ref<Draft>()
const saved = ref('')
const busy = ref(false)
const message = ref('')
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
useUnsaved(() => !!draft.value && text(draft.value) !== saved.value)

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
      zones.value = [...new Set(['UTC', browserZone, data.timeZone, ...Intl.supportedValuesOf('timeZone')])].sort()
        .map((value) => ({ value, label: readable(value) }))
      draft.value = toDraft(data)
      saved.value = text(draft.value)
      return
    }
  } catch {
    // The same as a refusal.
  }
  message.value = 'error.text'
}
onMounted(load)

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
  message.value = ''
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
    const { response, error } = await api.PUT(path, { body })
    if (response.ok) saved.value = JSON.stringify(body)
    else if ((error as Schemas['ErrorCollection'] | undefined)?.errors?.timeZone) errors.value.zone = 'schedule.zoneUnknown'
    message.value = response.ok ? 'signIn.saved' : errors.value.zone ? '' : 'issue.saveFailed'
  } catch {
    message.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
  if (errors.value.zone) void focusError(form.value)
}
</script>

<template>
  <section class="min-w-0 wrap-anywhere">
    <h2 class="mb-3 text-lg">{{ t(session.email ? 'schedule.title' : 'schedule.quiet') }}</h2>
    <p class="mb-3">{{ t('schedule.about') }}</p>
    <form v-if="draft" ref="form" @submit.prevent="save">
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
      <div data-zone class="max-w-md">
        <FormField :label="t('schedule.zone')" :hint="t(session.email ? 'schedule.zoneHint' : 'schedule.zoneQuiet')" :error="errors.zone && t(errors.zone)">
          <SelectInput v-model="draft.zone" :options="zones" />
        </FormField>
        <AppButton v-if="draft.zone !== browserZone" class="mb-4 max-w-full" @click="useBrowserZone">
          <i18n-t keypath="schedule.useZone" tag="span"><template #zone><bdi>{{ readable(browserZone) }}</bdi></template></i18n-t>
        </AppButton>
      </div>
      <AppButton type="submit" variant="primary" :aria-busy="busy">{{ t('action.save') }}</AppButton>
    </form>
    <AppButton v-else-if="message" @click="load">{{ t('error.retry') }}</AppButton>
    <LoadingSpinner v-else />
    <p role="status" class="mt-2">{{ message && t(message) }}</p>
  </section>
</template>
