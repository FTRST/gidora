<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import IconButton from '../ui/IconButton.vue'
import { useNotificationCount } from './count'

const { t } = useI18n()
const notifications = useNotificationCount()
const number = computed(() => notifications.count === 100 ? '99+' : notifications.count)
</script>

<template>
  <div class="relative">
    <IconButton to="/notifications" icon="bell" :label="number === undefined ? t('notification.title') : t('notification.count', { count: number })" />
    <span v-if="number" aria-hidden="true" class="pointer-events-none absolute top-0.5 end-0.5 min-w-4 rounded-full bg-accent px-1 text-center text-xs font-bold text-accent-ink"><bdi dir="ltr">{{ number }}</bdi></span>
  </div>
</template>
