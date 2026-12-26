<script setup lang="ts">
import { onMounted, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import TextInput from '../ui/TextInput.vue'

defineProps<{ passwords?: boolean }>()
const { t } = useI18n()
const path = '/rest/gidora/1/oidc/link'
const info = ref<{ name: string; linked: boolean; hasPassword: boolean }>()
const failed = ref(false)
const busy = ref(false)
const open = ref(false)
const current = ref('')
const error = ref('')
const heading = useTemplateRef<HTMLElement>('heading')

async function load() {
  failed.value = false
  try {
    const { data } = await api.GET(path)
    info.value = data
    failed.value = !data
  } catch {
    failed.value = true
  }
}
onMounted(load)
watch(open, () => {
  current.value = error.value = ''
})

async function remove() {
  if (busy.value || !info.value) return
  error.value = ''
  if (!current.value) {
    error.value = 'signIn.passwordMissing'
    return focusError('#unlink')
  }
  busy.value = true
  try {
    const { response } = await api.DELETE(path, { body: { current: current.value } })
    if (response.ok || response.status === 404 || response.status === 409) {
      if (response.status === 409) info.value.hasPassword = false
      else info.value.linked = false
      open.value = false
      void catchFocus(() => heading.value)
    } else if (response.status === 400) {
      error.value = 'password.wrong'
      void focusError('#unlink')
    } else error.value = 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!info" />
  <section v-else-if="info.name" class="grid min-w-0 justify-items-start gap-3 wrap-anywhere">
    <h2 ref="heading" tabindex="-1" class="text-lg tracking-normal normal-case">
      <i18n-t keypath="oidc.provider"><template #name><bdi>{{ info.name }}</bdi></template></i18n-t>
    </h2>
    <p role="status">{{ t(info.linked ? 'oidc.linked' : 'oidc.notLinked') }}</p>
    <p v-if="!info.linked">{{ t('oidc.first') }}</p>
    <!-- Without passwords, the link is the only way in. -->
    <template v-else-if="!passwords" />
    <p v-else-if="!info.hasPassword">{{ t('oidc.passwordNeeded') }}</p>
    <AppButton v-else class="max-w-full" @click="!busy && (open = true)">{{ t('oidc.remove') }}</AppButton>
    <AppDialog v-model:open="open" :title="t('oidc.remove')" :dirty="!!current">
      <form id="unlink" @submit.prevent="remove">
        <p class="mb-4">{{ t('oidc.warning') }}</p>
        <FormField :label="t('password.current')" :hint="error === 'password.wrong' ? t('oidc.passwordNeeded') : ''" :error="error && error !== 'issue.saveFailed' ? t(error) : ''">
          <TextInput v-model="current" type="password" autocomplete="current-password" />
        </FormField>
        <p role="alert" class="text-accent">{{ error === 'issue.saveFailed' ? t(error) : '' }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="unlink" variant="danger">{{ t('oidc.remove') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
