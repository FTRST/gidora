<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import { useDates } from '../app/dates'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import WebhookDialog from './WebhookDialog.vue'
import { arrived, message, path, type Webhook } from './webhooks'

const { t } = useI18n()
const { formatTime } = useDates()
const router = useRouter()
const list = ref<Webhook[]>()
const failed = ref(false)
const adding = ref(false)

async function load() {
  failed.value = false
  try {
    list.value = (await api.GET(path)).data
    failed.value = !list.value
  } catch {
    failed.value = true
  }
}
void load()
</script>

<template>
  <PageHeader :title="t('webhook.title')">
    <AppButton v-if="list" @click="adding = true">{{ t('webhook.add') }}</AppButton>
  </PageHeader>
  <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="!list" />
  <div v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('webhook.about') }}</p>
    <EmptyState v-if="!list.length" :title="t('webhook.none')" />
    <ul v-else>
      <li v-for="w in list" :key="w.id" class="border-t border-hair py-3">
        <RouterLink :to="'/people/webhooks/' + w.id" class="inline-flex min-h-11 items-center font-bold text-accent underline"><bdi>{{ w.name }}</bdi></RouterLink>
        <p :class="{ 'font-bold': w.state !== 'on' }">{{ t(message('state', w.state)) }}</p>
        <p class="text-muted">
          {{ w.lastTry ? t(arrived(w.lastTry) ? 'webhook.lastArrived' : 'webhook.lastFailed', { date: formatTime(w.lastTry.time) }) : t('webhook.untried') }}
          <template v-if="w.waiting"> · {{ t('webhook.waitingCount', { count: w.waiting }) }}</template>
        </p>
      </li>
    </ul>
  </div>
  <WebhookDialog v-model:open="adding" @finished="router.push('/people/webhooks/' + $event.id)" />
</template>
