<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'

const PATH = '/rest/gidora/1/device-settings'
const { t } = useI18n()
const session = useSessionStore()
const enabled = ref<boolean>()
const loadFailed = ref(false)
const failed = ref(false)
const busy = ref(false)

async function load() {
  loadFailed.value = false
  try {
    enabled.value = (await api.GET(PATH)).data?.enabled
  } catch {
    // Handled below, like an answer without data.
  }
  loadFailed.value = enabled.value === undefined
}
onMounted(load)

async function toggle() {
  if (busy.value) return
  busy.value = true
  failed.value = false
  const next = !enabled.value
  try {
    const { response } = await api.PUT(PATH, { body: { enabled: next } })
    if (response.ok) session.push = enabled.value = next
    failed.value = !response.ok
  } catch {
    failed.value = true
  }
  busy.value = false
}
</script>

<template>
  <PageHeader :title="t('device.title')" />
  <EmptyState v-if="loadFailed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <LoadingSpinner v-else-if="enabled === undefined" />
  <div v-else class="grid max-w-prose justify-items-start gap-4 wrap-anywhere">
    <p role="status" class="font-bold">{{ t(enabled ? 'device.serverOn' : 'device.serverOff') }}</p>
    <p>{{ t('device.server') }}</p>
    <p>{{ t('device.service') }}</p>
    <AppButton :variant="enabled ? undefined : 'primary'" class="max-w-full" :aria-busy="busy" @click="toggle">{{ t(enabled ? 'device.disable' : 'device.enable') }}</AppButton>
    <div role="alert"><p v-if="failed" class="font-bold text-accent">{{ t('issue.saveFailed') }}</p></div>
  </div>
</template>
