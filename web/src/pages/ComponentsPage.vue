<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDates } from '../app/dates'
import { focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import DateTimeInput from '../ui/DateTimeInput.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SelectInput from '../ui/SelectInput.vue'
import SeriesChart, { type Series } from '../ui/SeriesChart.vue'
import TabPanel from '../ui/TabPanel.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'

// Every shared component on one page. The browser tests measure this page.
const { t } = useI18n()
const errors = ref(false)
const text = ref('')
const status = ref('open')
const statuses = computed(() => [
  { value: 'open', label: t('components.open') },
  { value: 'done', label: t('components.done') },
])
const dialogOpen = ref(false)
const moment = ref('')
const name = ref('')
// A made-up form with many settings, and a dialog that opens inside its own.
const events = ['notify.assignment', 'notify.comment', 'notify.mention', 'notify.status', 'notify.message', 'notify.rule'] as const
const blank = () => ({ name: '', status: 'open', description: '', ways: events.map(() => 'notify.inApp'), people: ['Ada Bello', 'Mei Tanaka', 'Noam Levy', 'Rin Sato', 'Sam Former'] })
const largeOpen = ref(false)
const settings = ref(blank())
const nameError = ref('')
const changed = computed(() => JSON.stringify(settings.value) !== JSON.stringify(blank()))
const ways = computed(() => (['notify.all', 'notify.inApp', 'notify.none'] as const).map((way) => ({ value: way, label: t(way) })))
const tabs = computed(() => [
  { key: 'general', label: t('components.general'), error: !!nameError.value },
  { key: 'notifications', label: t('notification.title') },
  { key: 'people', label: t('people.title') },
])
function openLarge() {
  settings.value = blank()
  nameError.value = ''
  largeOpen.value = true
}
function saveSettings() {
  nameError.value = settings.value.name.trim() ? '' : t('people.nameError')
  if (nameError.value) return focusError('#large-form')
  largeOpen.value = false
}
const adding = ref(false)
const person = ref('')
const personError = ref('')
function openPerson() {
  person.value = personError.value = ''
  adding.value = true
}
function addPerson() {
  personError.value = person.value.trim() ? '' : t('people.nameError')
  if (personError.value) return focusError('#person-form')
  settings.value.people.push(person.value.trim())
  adding.value = false
}
const { formatDate, formatShort } = useDates()
const days = computed(() => ['2027-01-04', '2027-01-05', '2027-01-06', '2027-01-07'].map((day) => ({ short: formatShort(day), long: formatDate(day) })))
const series = computed<Series[]>(() => [
  { name: t('report.openWork'), values: [8, 5.5, 6, undefined], look: 'main' },
  { name: t('report.finishedWork'), values: [0, 2.5, 4, undefined], look: 'done' },
  { name: t('report.guideline'), values: [8, 5.33, 2.67, 0], look: 'guide' },
])
</script>

<template>
  <PageHeader :title="t('components.title')">
    <AppButton @click="errors = !errors">{{ errors ? t('components.hideErrors') : t('components.showErrors') }}</AppButton>
  </PageHeader>
  <div class="grid gap-8">
    <section>
      <h2 class="mb-3 text-lg">{{ t('components.formRows') }}</h2>
      <form @submit.prevent>
        <FormRow>
          <FormField :label="t('components.search')" :error="errors ? t('components.searchError') : ''"><TextInput v-model="text" type="search" /></FormField>
          <FormField :label="t('components.status')" :hint="t('components.statusHint')"><SelectInput v-model="status" :options="statuses" /></FormField>
          <FormActions>
            <AppButton type="submit" variant="primary">{{ t('components.apply') }}</AppButton>
            <AppButton>{{ t('components.clear') }}</AppButton>
          </FormActions>
        </FormRow>
        <FormRow>
          <FormField :label="t('components.longLabel')"><TextInput type="email" /></FormField>
          <FormActions><AppButton type="submit">{{ t('components.add') }}</AppButton></FormActions>
        </FormRow>
      </form>
    </section>
    <section>
      <h2 class="mb-3 text-lg">{{ t('components.buttons') }}</h2>
      <div class="flex flex-wrap gap-2">
        <AppButton variant="primary">{{ t('components.apply') }}</AppButton>
        <AppButton>{{ t('components.clear') }}</AppButton>
        <AppButton variant="danger">{{ t('components.delete') }}</AppButton>
        <AppButton disabled>{{ t('components.disabled') }}</AppButton>
      </div>
    </section>
    <section>
      <h2 class="mb-3 text-lg">{{ t('components.dialog') }}</h2>
      <div class="flex flex-wrap gap-2">
        <AppButton @click="dialogOpen = true">{{ t('components.openDialog') }}</AppButton>
        <AppButton @click="openLarge">{{ t('components.openLargeDialog') }}</AppButton>
      </div>
      <AppDialog v-model:open="dialogOpen" :title="t('components.dialog')" :dirty="name + moment !== ''" @update:open="name = moment = ''">
        <FormField :label="t('components.name')" :hint="t('components.nameHint')"><TextInput v-model="name" /></FormField>
        <FormField :label="t('fields.datetime')"><DateTimeInput v-model="moment" /></FormField>
        <template #footer>
          <AppButton @click="dialogOpen = false">{{ t('action.cancel') }}</AppButton>
          <AppButton variant="primary" @click="dialogOpen = false">{{ t('action.save') }}</AppButton>
        </template>
      </AppDialog>
      <AppDialog v-model:open="largeOpen" large :title="t('components.largeDialog')" :tabs="tabs" :dirty="changed">
        <template v-if="largeOpen">
          <form id="large-form" novalidate @submit.prevent="saveSettings">
            <TabPanel tab="general">
              <FormField :label="t('components.name') + ' *'" :error="nameError"><TextInput v-model="settings.name" /></FormField>
              <FormField :label="t('components.status')"><SelectInput v-model="settings.status" :options="statuses" /></FormField>
              <FormField :label="t('issue.description')"><TextArea v-model="settings.description" /></FormField>
            </TabPanel>
            <TabPanel tab="notifications">
              <FormField v-for="(event, i) in events" :key="event" :label="t(event)"><SelectInput v-model="settings.ways[i]" :options="ways" /></FormField>
            </TabPanel>
            <TabPanel tab="people">
              <ul class="mb-4 divide-y divide-hair">
                <li v-for="(name, i) in settings.people" :key="i" class="py-3 wrap-anywhere"><bdi>{{ name }}</bdi></li>
              </ul>
              <AppButton @click="openPerson">{{ t('people.add') }}</AppButton>
            </TabPanel>
          </form>
          <AppDialog v-model:open="adding" :title="t('people.add')" :dirty="person !== ''">
            <form id="person-form" novalidate @submit.prevent="addPerson">
              <FormField :label="t('components.name') + ' *'" :error="personError"><TextInput v-model="person" /></FormField>
            </form>
            <template #footer="{ close }">
              <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
              <AppButton type="submit" form="person-form" variant="primary">{{ t('components.add') }}</AppButton>
            </template>
          </AppDialog>
        </template>
        <template #footer="{ close }">
          <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
          <AppButton type="submit" form="large-form" variant="primary">{{ t('action.save') }}</AppButton>
        </template>
      </AppDialog>
    </section>
    <section>
      <h2 class="mb-3 text-lg">{{ t('components.states') }}</h2>
      <LoadingSpinner />
      <EmptyState :title="t('components.emptyTitle')" :text="t('components.emptyText')"><AppButton variant="primary">{{ t('components.add') }}</AppButton></EmptyState>
    </section>
    <section class="min-w-0">
      <h2 class="mb-3 text-lg">{{ t('components.chart') }}</h2>
      <div class="grid gap-6">
        <SeriesChart :title="t('report.burndown')" :axis="t('report.day')" :labels="days" :series="series" />
        <SeriesChart bars :title="t('components.chart')" :axis="t('report.day')" :labels="days" :series="series.slice(0, 2)" />
      </div>
    </section>
  </div>
</template>
