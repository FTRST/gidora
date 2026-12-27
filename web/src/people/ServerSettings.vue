<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import AppButton from '../ui/AppButton.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextArea from '../ui/TextArea.vue'
import TextInput from '../ui/TextInput.vue'

const { t } = useI18n()
const path = '/rest/gidora/1/server-settings'
const days = ref('')
const message = ref('')
const enabled = ref(false)
const everyone = ref(false)
const dismissible = ref(true)
const original = ref('')
const failed = ref(false)
const busy = ref(false)
const result = ref('')
const checked = ref(false)
const fields = computed(() => JSON.stringify([days.value, message.value, enabled.value, everyone.value, dismissible.value]))
const dirty = computed(() => !!original.value && fields.value !== original.value)
useUnsaved(() => dirty.value)

async function load() {
  failed.value = false
  try {
    const { data } = await api.GET(path)
    if (!data?.banner) { failed.value = true; return }
    days.value = String(data.days)
    message.value = data.banner.message ?? ''
    enabled.value = !!data.banner.isEnabled
    everyone.value = data.banner.visibility === 'public'
    dismissible.value = !!data.banner.isDismissible
    original.value = fields.value
  } catch {
    failed.value = true
  }
}
onMounted(load)

const dayError = computed(() => checked.value && (!/^\d+$/.test(days.value) || Number(days.value) < 30 || Number(days.value) > 3650))
const textError = computed(() => checked.value && (message.value.includes('\0') || [...message.value].length > 500 || enabled.value && !message.value.trim()))

async function save() {
  if (busy.value) return
  result.value = ''
  checked.value = true
  if (dayError.value || textError.value) return focusError('#server-settings')
  busy.value = true
  const sent = fields.value
  try {
    const { response } = await api.PUT(path, { body: {
      days: Number(days.value),
      banner: { message: message.value, isEnabled: enabled.value, visibility: everyone.value ? 'public' : 'private', isDismissible: dismissible.value },
    } })
    if (response.ok) {
      original.value = sent
      dispatchEvent(new Event('gidora-announcement'))
    }
    result.value = response.ok ? 'signIn.saved' : 'issue.saveFailed'
  } catch {
    result.value = 'issue.saveFailed'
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
  <LoadingSpinner v-else-if="!original" />
  <form v-else id="server-settings" class="max-w-xl wrap-anywhere" @submit.prevent="save">
    <FormField :label="t('audit.notice')" :hint="t('audit.hint')" :error="textError ? t('audit.invalid') : ''"><TextArea v-model="message" /></FormField>
    <CheckBox v-model="enabled" :label="t('audit.show')" />
    <CheckBox v-model="everyone" :label="t('audit.public')" />
    <CheckBox v-model="dismissible" :label="t('audit.dismissible')" />
    <div class="mt-6 border-t-2 border-rule pt-5">
      <FormField :label="t('audit.days')" :hint="t('audit.expiry')" :error="dayError ? t('audit.range') : ''"><TextInput v-model="days" inputmode="numeric" /></FormField>
    </div>
    <AppButton type="submit" variant="primary">{{ t('action.save') }}</AppButton>
    <p role="status" class="mt-2 font-bold">{{ result && !(dirty && result === 'signIn.saved') ? t(result) : '' }}</p>
  </form>
</template>
