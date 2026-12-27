<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus } from '../app/focus'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'

const { t } = useI18n()
const session = useSessionStore()
const route = useRoute()
const notice = ref<Schemas['AnnouncementBannerConfiguration']>()
const key = computed(() => 'gidora.announcement.' + (session.user?.accountId ?? 'guest'))
let request = 0
let dismissed = ''

async function load() {
  const current = ++request
  if (session.status !== 'signedIn' && session.status !== 'signedOut') return
  try {
    const { data } = await api.GET('/rest/gidora/1/announcement')
    if (current !== request) return
    notice.value = data?.isDismissible && data.hashId === dismissed ? undefined : data
  } catch {
    // Try again on the next page.
  }
}
watch([key, () => session.status], () => {
  notice.value = undefined
  dismissed = ''
  try { dismissed = localStorage.getItem(key.value) ?? '' } catch { /* storage can be blocked */ }
  void load()
}, { immediate: true })
watch(() => route.path, load)
addEventListener('gidora-announcement', load)
onBeforeUnmount(() => removeEventListener('gidora-announcement', load))

function dismiss() {
  dismissed = notice.value?.hashId ?? ''
  try { localStorage.setItem(key.value, dismissed) } catch { /* keep it in memory */ }
  notice.value = undefined
  void catchFocus(() => document.querySelector('main h1'))
}
</script>

<template>
  <aside :aria-label="t('audit.notice')">
    <div role="status" aria-atomic="true">
      <p v-if="notice" class="bg-tag px-4 py-3 font-bold whitespace-pre-wrap wrap-anywhere" dir="auto">{{ notice.message }}</p>
    </div>
    <div v-if="notice?.isDismissible" class="bg-tag px-4 pb-3">
      <AppButton @click="dismiss">{{ t('audit.dismiss') }}</AppButton>
    </div>
  </aside>
</template>
