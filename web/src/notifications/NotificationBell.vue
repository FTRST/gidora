<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import IconButton from '../ui/IconButton.vue'
import { useNotificationCount } from './count'

const { t, n } = useI18n()
const notifications = useNotificationCount()
const number = computed(() => notifications.count === 100 ? n(99) + '+' : notifications.count && n(notifications.count))

// Read aloud when the reader pauses, and rarely, however many arrive.
const spoken = ref('')
let last = 0
watch(() => notifications.count, async (now, before) => {
  if (now === undefined || before === undefined || now <= before || Date.now() - last < 600_000) return
  last = Date.now()
  spoken.value = ''
  await nextTick()
  spoken.value = 'notification.arrived'
})
</script>

<template>
  <div class="relative flex">
    <IconButton to="/notifications" icon="bell" :label="number === undefined ? t('notification.title') : t('notification.count', { count: number })" />
    <span aria-live="polite" class="sr-only">{{ spoken && t(spoken) }}</span>
    <span v-if="number" aria-hidden="true" class="pointer-events-none absolute top-0.5 end-0.5 min-w-4 rounded-full bg-accent px-1 text-center text-xs font-bold text-accent-ink"><bdi dir="ltr">{{ number }}</bdi></span>
  </div>
</template>
