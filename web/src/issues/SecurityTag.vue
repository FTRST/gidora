<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AppIcon from '../ui/AppIcon.vue'

defineProps<{ name?: string }>()
const { t } = useI18n()
</script>

<template>
  <span v-if="name" class="flex min-w-0 items-center gap-1 text-sm font-bold wrap-anywhere">
    <AppIcon name="lock" /><span class="sr-only">{{ t('issue.security') }} </span><bdi>{{ name }}</bdi>
  </span>
</template>
