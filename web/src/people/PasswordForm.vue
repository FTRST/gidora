<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'

const props = defineProps<{ reset?: boolean }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const current = ref('')
const password = ref('')
const busy = ref(false)
const message = ref('')
const wrong = ref(false)
const invalid = ref(false)
useUnsaved(() => !!(current.value || password.value))

async function save() {
  if (busy.value) return
  message.value = ''
  wrong.value = false
  const length = [...password.value].length
  invalid.value = length < 12 || length > 128
  if (invalid.value) return focusError('#password-form')
  busy.value = true
  try {
    const path = '/rest/gidora/1/password'
    const { response } = props.reset
      ? await api.POST(path, { body: { token: route.hash.slice(1), password: password.value } })
      : await api.PUT(path, { body: { current: current.value, password: password.value } })
    if (response.ok) {
      current.value = password.value = ''
      message.value = 'password.saved'
      if (props.reset) {
        await session.load()
        await router.replace('/sign-in')
      }
    } else if (response.status === 429) message.value = 'signIn.limited'
    else if (response.status !== 400) message.value = response.status === 403 ? 'signIn.passwordsOff' : 'issue.saveFailed'
    else if (props.reset) message.value = 'password.expired'
    else {
      wrong.value = true
      void focusError('#password-form')
    }
  } catch {
    message.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="max-w-md">
    <PageHeader v-if="reset" :title="t('password.set')" />
    <h2 v-else class="mb-3 text-lg">{{ t('password.change') }}</h2>
    <form id="password-form" @submit.prevent="save">
      <FormField v-if="!reset" :label="t('password.current')" :error="wrong ? t('password.wrong') : ''">
        <TextInput v-model="current" type="password" autocomplete="current-password" />
      </FormField>
      <FormField :label="t('password.new')" :hint="invalid ? '' : t('password.length')" :error="invalid ? t('password.length') : ''">
        <TextInput v-model="password" type="password" autocomplete="new-password" />
      </FormField>
      <AppButton type="submit" variant="primary">{{ t('action.save') }}</AppButton>
      <p role="status" class="mt-2">{{ message && t(message) }}</p>
    </form>
  </section>
</template>
