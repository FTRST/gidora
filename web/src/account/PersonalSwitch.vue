<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import AppButton from '../ui/AppButton.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'

const { path, words } = defineProps<{
  path: '/rest/gidora/1/auto-watch' | '/rest/gidora/1/email-notifications'
  /** Message keys. */
  words: { title: string; text: string; on: string; off: string }
}>()
const { t } = useI18n()
const enabled = ref<boolean>()
const failed = ref(false)
const busy = ref(false)

async function update() {
  if (busy.value) return
  busy.value = true
  try {
    if (enabled.value === undefined || failed.value) {
      const { data } = await api.GET(path)
      enabled.value = data
      failed.value = data === undefined
    } else {
      const { response } = await api.PUT(path, { body: !enabled.value })
      failed.value = !response.ok
      if (response.ok) enabled.value = !enabled.value
    }
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
onMounted(update)
</script>

<template>
  <section class="grid min-w-0 justify-items-start gap-3 wrap-anywhere">
    <h2 class="text-lg">{{ t(words.title) }}</h2>
    <p>{{ t(words.text) }}</p>
    <LoadingSpinner v-if="enabled === undefined && !failed" />
    <AppButton v-else class="max-w-full" :aria-busy="busy" @click="update">
      {{ failed ? t('error.retry') : t(enabled ? words.off : words.on) }}
    </AppButton>
    <p v-if="failed" role="alert" class="font-bold text-accent">{{ t('error.text') }}</p>
  </section>
</template>
