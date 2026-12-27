<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'

const { t, n } = useI18n()
const path = '/rest/gidora/1/server-settings'
type Settings = Required<Pick<Schemas['ServerSettings'], 'days' | 'banner'>>
const saved = ref<Settings>()
const open = ref(false)
const days = ref('')
const message = ref('')
const enabled = ref(false)
const everyone = ref(false)
const dismissible = ref(true)
let before = ''
const failed = ref(false)
const busy = ref(false)
const result = ref('')
const error = ref('')
const checked = ref(false)
const fields = computed(() => JSON.stringify([days.value, message.value, enabled.value, everyone.value, dismissible.value]))
const dirty = computed(() => fields.value !== before)

const state = (on?: boolean) => t(on ? 'webhook.state.on' : 'webhook.state.off')

async function load() {
  failed.value = false
  try {
    const { data } = await api.GET(path)
    if (data?.banner) saved.value = { days: data.days, banner: data.banner }
    else failed.value = true
  } catch {
    failed.value = true
  }
}
onMounted(load)

function start() {
  if (busy.value || !saved.value) return
  const { days: kept, banner } = saved.value
  days.value = String(kept)
  message.value = banner.message ?? ''
  enabled.value = !!banner.isEnabled
  everyone.value = banner.visibility === 'public'
  dismissible.value = !!banner.isDismissible
  before = fields.value
  checked.value = false
  result.value = error.value = ''
  open.value = true
}

const dayError = computed(() => checked.value && (!/^\d+$/.test(days.value) || Number(days.value) < 30 || Number(days.value) > 3650))
const textError = computed(() => checked.value && (message.value.includes('\0') || [...message.value].length > 500 || enabled.value && !message.value.trim()))

async function save() {
  if (busy.value) return
  error.value = ''
  checked.value = true
  if (dayError.value || textError.value) return focusError('#server-settings')
  busy.value = true
  const body: Settings = {
    days: Number(days.value),
    banner: { message: message.value, isEnabled: enabled.value, visibility: everyone.value ? 'public' : 'private', isDismissible: dismissible.value },
  }
  try {
    const { response } = await api.PUT(path, { body })
    if (response.ok) {
      saved.value = body
      result.value = 'signIn.saved'
      open.value = false
      dispatchEvent(new Event('gidora-announcement'))
    } else error.value = 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <PageHeader :title="t('audit.settings')">
    <RouterLink class="inline-flex min-h-11 items-center font-bold text-accent underline" to="/people/audit">{{ t('audit.title') }}</RouterLink>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!saved" />
  <div v-else class="max-w-xl wrap-anywhere">
    <dl class="mb-4 grid gap-3">
      <div><dt class="font-bold">{{ t('audit.notice') }}</dt><dd v-if="saved.banner.message" dir="auto" class="whitespace-pre-wrap">{{ saved.banner.message }}</dd><dd v-else>{{ t('issue.none') }}</dd></div>
      <div><dt class="font-bold">{{ t('audit.show') }}</dt><dd>{{ state(saved.banner.isEnabled) }}</dd></div>
      <div><dt class="font-bold">{{ t('audit.public') }}</dt><dd>{{ state(saved.banner.visibility === 'public') }}</dd></div>
      <div><dt class="font-bold">{{ t('audit.dismissible') }}</dt><dd>{{ state(saved.banner.isDismissible) }}</dd></div>
      <div><dt class="font-bold">{{ t('audit.days') }}</dt><dd>{{ n(saved.days) }}</dd></div>
    </dl>
    <AppButton @click="start">{{ t('fields.editSettings') }}</AppButton>
    <p role="status" class="mt-2 font-bold">{{ result && t(result) }}</p>
    <AppDialog v-model:open="open" :title="t('audit.settings')" :dirty="dirty">
      <form v-if="open" id="server-settings" class="wrap-anywhere" novalidate @submit.prevent="save">
        <FormField :label="t('audit.notice')" :hint="t('audit.hint')" :error="textError ? t('audit.invalid') : ''"><TextArea v-model="message" /></FormField>
        <CheckBox v-model="enabled" :label="t('audit.show')" />
        <CheckBox v-model="everyone" :label="t('audit.public')" />
        <CheckBox v-model="dismissible" :label="t('audit.dismissible')" />
        <div class="mt-6 border-t-2 border-rule pt-5">
          <FormField :label="t('audit.days')" :hint="t('audit.expiry')" :error="dayError ? t('audit.range') : ''"><TextInput v-model="days" inputmode="numeric" /></FormField>
        </div>
        <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="server-settings" variant="primary" :aria-busy="busy">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </div>
</template>
