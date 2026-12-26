<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { focusError } from '../app/focus'
import { afterSignIn } from '../router'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import PageHeader from '../ui/PageHeader.vue'
import TextInput from '../ui/TextInput.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const email = ref('')
const password = ref('')
const tried = ref(false)
const busy = ref(false)
const problem = ref<'wrong' | 'failed'>()
const emailError = computed(() => (tried.value && !email.value.trim() ? t('signIn.emailMissing') : ''))
const passwordError = computed(() => (tried.value && !password.value ? t('signIn.passwordMissing') : ''))

async function submit() {
  tried.value = true
  if (emailError.value || passwordError.value) return focusError('#sign-in')
  if (busy.value) return
  busy.value = true
  problem.value = undefined
  const result = await session.signIn(email.value, password.value)
  if (result === 'done') await router.replace(afterSignIn(route.query.to))
  else problem.value = result
  busy.value = false
}
</script>

<template>
  <div class="mx-auto max-w-sm">
    <PageHeader :title="t('signIn.title')" />
    <!-- The page checks the fields itself, so messages are in the chosen language. -->
    <form id="sign-in" novalidate @submit.prevent="submit">
      <FormField :label="t('signIn.email')" :error="emailError"><TextInput v-model="email" type="email" autocomplete="username" /></FormField>
      <FormField :label="t('signIn.password')" :error="passwordError"><TextInput v-model="password" type="password" autocomplete="current-password" /></FormField>
      <div role="alert">
        <p v-if="problem" class="mb-4 font-bold text-accent">{{ problem === 'wrong' ? t('signIn.wrong') : `${t('error.title')}. ${t('error.text')}` }}</p>
      </div>
      <AppButton type="submit" variant="primary" class="w-full">{{ t('signIn.submit') }}</AppButton>
    </form>
  </div>
</template>
