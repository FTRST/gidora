<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import AppButton from '../ui/AppButton.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextArea from '../ui/TextArea.vue'

const { t } = useI18n()
const path = '/rest/gidora/1/sign-in-settings'
const saved = ref<Schemas['SignInSettings']>()
const domains = ref('')
const passwords = ref(true)
const failed = ref(false)
const busy = ref(false)
const message = ref('')
const wrong = ref(false)
const text = (settings: Schemas['SignInSettings']) => settings.accountDomains.join('\n')
useUnsaved(() => !!saved.value && (domains.value !== text(saved.value) || passwords.value !== saved.value.passwords))
// Only someone who came through the provider knows that it works.
const locked = computed(() => !!saved.value?.passwords && !saved.value.viaProvider)

async function load() {
  failed.value = false
  try {
    const { data } = await api.GET(path)
    if (data) {
      saved.value = data
      domains.value = text(data)
      passwords.value = data.passwords
    } else failed.value = true
  } catch {
    failed.value = true
  }
}
onMounted(load)

async function save() {
  if (busy.value) return
  busy.value = true
  wrong.value = false
  message.value = ''
  try {
    const { response } = await api.PUT(path, { body: { passwords: passwords.value, accountDomains: domains.value.split(/[\s,;]+/).filter(Boolean) } })
    if (response.ok) {
      await load()
      message.value = 'signIn.saved'
    } else if (response.status === 400) {
      wrong.value = true
      void focusError('#sign-in-settings')
    } else message.value = response.status === 409 ? 'signIn.allowFirst' : 'issue.saveFailed'
  } catch {
    message.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <PageHeader :title="t('signIn.settings')" />
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!saved" />
  <EmptyState v-else-if="!saved.provider && saved.passwords" :title="t('signIn.noProvider')" :text="t('signIn.noProviderText')" />
  <form v-else id="sign-in-settings" class="max-w-xl" novalidate @submit.prevent="save">
    <FormField :label="t('signIn.domains')" :hint="t('signIn.domainsHint')" :error="wrong ? t('signIn.domainsWrong') : ''">
      <TextArea v-model="domains" />
    </FormField>
    <CheckBox v-model="passwords" :disabled="locked" :label="t('signIn.allow')" :hint="t(locked ? 'signIn.allowFirst' : 'signIn.allowHint')" />
    <AppButton type="submit" variant="primary" class="mt-3">{{ t('action.save') }}</AppButton>
    <p role="status" class="mt-2">{{ message && t(message) }}</p>
  </form>
</template>
