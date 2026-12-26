<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useUnsaved } from '../app/unsaved'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'

type Settings = Required<Schemas['NotificationSettings']>
type Kind = keyof Settings
const kinds = ['assignment', 'mention', 'status', 'comment'] as const
const path = '/rest/gidora/1/notification-settings'
const { t } = useI18n()
const session = useSessionStore()
const saved = ref<Settings>()
const draft = ref<Settings>()
const busy = ref(false)
const label = (kind: Kind) => `notify.${kind}`
const message = ref('')
const changed = computed(() => kinds.filter((k) => draft.value?.[k] !== saved.value?.[k]))
useUnsaved(() => changed.value.length > 0)

// Without email, both of the first two mean the same.
const options = computed(() => (session.email ? ['all', 'app', 'none'] : ['all', 'none']).map((value) => ({
  value, label: t(value === 'all' && !session.email ? 'notify.inApp' : `notify.${value}`),
})))
const shown = (kind: Kind) => draft.value![kind] === 'app' && !session.email ? 'all' : draft.value![kind]

async function load() {
  message.value = ''
  try {
    saved.value = (await api.GET(path)).data as Settings | undefined
    draft.value = saved.value && { ...saved.value }
  } catch {
    saved.value = undefined
  }
  if (!saved.value) message.value = 'error.text'
}
onMounted(load)

async function save() {
  if (busy.value || !draft.value) return
  busy.value = true
  message.value = ''
  const sent = { ...draft.value }
  try {
    const { response } = await api.PUT(path, { body: Object.fromEntries(changed.value.map((k) => [k, sent[k]])) })
    if (response.ok) saved.value = sent
    message.value = response.ok ? 'signIn.saved' : 'issue.saveFailed'
  } catch {
    message.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="min-w-0 wrap-anywhere">
    <h2 class="mb-3 text-lg">{{ t('notification.title') }}</h2>
    <p class="mb-3">{{ t('notify.about') }}</p>
    <form v-if="draft" class="max-w-md" @submit.prevent="save">
      <FormField v-for="kind in kinds" :key="kind" :label="t(label(kind))">
        <SelectInput :model-value="shown(kind)" :options="options" @update:model-value="draft[kind] = $event as Settings[Kind]" />
      </FormField>
      <AppButton type="submit" variant="primary" :aria-busy="busy">{{ t('action.save') }}</AppButton>
    </form>
    <AppButton v-else-if="message" @click="load">{{ t('error.retry') }}</AppButton>
    <LoadingSpinner v-else />
    <p role="status" class="mt-2">{{ message && t(message) }}</p>
  </section>
</template>
