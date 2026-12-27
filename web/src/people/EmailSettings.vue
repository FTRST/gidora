<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import SendEmail from './SendEmail.vue'

const { t } = useI18n()
const session = useSessionStore()
const path = '/rest/gidora/1/email'
const settings = ref<Schemas['EmailSettings']>()
const failed = ref(false)
const open = ref(false)
/** Whether emails about comments get the comment's text, as chosen in the dialog. */
const commentText = ref(false)
const busy = ref(false)
const message = ref('')
const error = ref('')
/** How Gidora signs in to the mail server, as a message key. */
const signInLabel = computed(() => ({
  none: 'email.signInNone', password: 'email.signInPassword', oauth: 'email.signInOauth',
})[settings.value?.signIn ?? 'none'])

async function load() {
  failed.value = false
  try {
    settings.value = (await api.GET(path)).data
    failed.value = !settings.value
  } catch {
    failed.value = true
  }
}
onMounted(load)

function start() {
  if (busy.value || !settings.value) return
  commentText.value = settings.value.commentText
  message.value = error.value = ''
  open.value = true
}

async function save() {
  if (busy.value || !settings.value) return
  busy.value = true
  error.value = ''
  const sent = commentText.value
  try {
    const { response } = await api.PUT(path, { body: { commentText: sent } })
    if (response.ok) {
      settings.value = { ...settings.value, commentText: sent }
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
  <PageHeader :title="t('email.title')" />
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!settings" />
  <template v-else>
    <EmptyState v-if="!settings.server" :title="t('email.off')" :text="t('email.offText')" />
    <div v-else class="grid max-w-xl gap-4 wrap-anywhere">
      <dl class="grid gap-3">
        <div><dt class="font-bold">{{ t('email.server') }}</dt><dd><bdi>{{ settings.server }}</bdi></dd></div>
        <div><dt class="font-bold">{{ t('email.from') }}</dt><dd><bdi>{{ settings.from }}</bdi></dd></div>
        <div><dt class="font-bold">{{ t('email.signIn') }}</dt><dd>{{ t(signInLabel) }}</dd></div>
      </dl>
      <p class="text-muted">{{ t('email.fixed') }}</p>
      <SendEmail :address="session.user?.emailAddress ?? ''" />
    </div>
    <!-- The choice can be made before a mail server is there. -->
    <section class="mt-6 max-w-xl wrap-anywhere">
      <dl class="mb-3"><dt class="font-bold">{{ t('email.commentText') }}</dt><dd>{{ t(settings.commentText ? 'webhook.state.on' : 'webhook.state.off') }}</dd></dl>
      <AppButton @click="start">{{ t('fields.editSettings') }}</AppButton>
      <p role="status" class="mt-2">{{ message && t(message) }}</p>
    </section>
    <AppDialog v-model:open="open" :title="t('email.title')" :dirty="commentText !== settings.commentText">
      <form v-if="open" id="email-settings" @submit.prevent="save">
        <CheckBox v-model="commentText" :label="t('email.commentText')" :hint="t('email.commentTextHint')" />
        <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="email-settings" variant="primary" :aria-busy="busy">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </template>
</template>
