<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import { kinds, useChoices, type Kind } from './choices'

type Settings = Required<Schemas['NotificationSettings']>
const path = '/rest/gidora/1/notification-settings'
const { t } = useI18n()
const { shown, name, options } = useChoices()
const saved = ref<Settings>()
const draft = ref<Settings>()
const open = ref(false)
const busy = ref(false)
const label = (kind: Kind) => `notify.${kind}`
const message = ref('')
const error = ref('')
const changed = computed(() => kinds.filter((k) => draft.value?.[k] !== saved.value?.[k]))

async function load() {
  message.value = ''
  try {
    saved.value = (await api.GET(path)).data as Settings | undefined
  } catch {
    saved.value = undefined
  }
  if (!saved.value) message.value = 'error.text'
}
onMounted(load)

function start() {
  if (busy.value || !saved.value) return
  draft.value = { ...saved.value }
  message.value = error.value = ''
  open.value = true
}

async function save() {
  if (busy.value || !draft.value) return
  busy.value = true
  error.value = ''
  const sent = { ...draft.value }
  try {
    const { response } = await api.PUT(path, { body: Object.fromEntries(changed.value.map((k) => [k, sent[k]])) })
    if (response.ok) {
      saved.value = sent
      message.value = 'signIn.saved'
      open.value = false
    } else error.value = 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="min-w-0 wrap-anywhere">
    <h2 id="notification-settings-title" class="mb-3 text-lg">{{ t('notification.title') }}</h2>
    <p class="mb-3">{{ t('notify.about') }}</p>
    <template v-if="saved">
      <dl class="mb-3 grid gap-3">
        <div v-for="kind in kinds" :key="kind"><dt class="font-bold">{{ t(label(kind)) }}</dt><dd>{{ name(saved[kind]) }}</dd></div>
      </dl>
      <AppButton aria-describedby="notification-settings-title" @click="start">{{ t('fields.editSettings') }}</AppButton>
    </template>
    <AppButton v-else-if="message" @click="load">{{ t('error.retry') }}</AppButton>
    <LoadingSpinner v-else />
    <p role="status" class="mt-2">{{ message && t(message) }}</p>
    <AppDialog v-model:open="open" :title="t('notification.title')" :dirty="changed.length > 0">
      <form v-if="open && draft" id="notification-settings" @submit.prevent="save">
        <FormField v-for="kind in kinds" :key="kind" :label="t(label(kind))">
          <SelectInput :model-value="shown(draft[kind])" :options="options()" @update:model-value="draft[kind] = $event as Settings[Kind]" />
        </FormField>
        <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="notification-settings" variant="primary" :aria-busy="busy">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
