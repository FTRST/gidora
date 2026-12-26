<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import ApiTokens from '../account/ApiTokens.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import PageHeader from '../ui/PageHeader.vue'

const { t } = useI18n()
const session = useSessionStore()
const failed = ref(false)
async function signOut() {
  failed.value = !(await session.signOut())
}
</script>

<template>
  <PageHeader :title="t('account.title')">
    <AppButton @click="signOut">{{ t('account.signOut') }}</AppButton>
  </PageHeader>
  <div role="alert">
    <p v-if="failed" class="mb-4 font-bold text-accent">{{ `${t('error.title')}. ${t('error.text')}` }}</p>
  </div>
  <div class="grid max-w-3xl gap-8">
    <div v-if="session.user" class="min-w-0 wrap-anywhere">
      <p class="text-lg font-bold"><bdi>{{ session.user.displayName }}</bdi></p>
      <p class="text-muted"><bdi>{{ session.user.emailAddress }}</bdi></p>
    </div>
    <ApiTokens />
  </div>
</template>
