<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// Says which deleted projects still use what someone wants to delete.
defineProps<{ projects: string }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="projects" role="alert" class="grow wrap-anywhere">
    <p class="font-bold text-accent">{{ t('trash.blocked') }} <bdi>{{ projects }}</bdi></p>
    <RouterLink to="/deleted-projects" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('trash.title') }}</RouterLink>
  </div>
</template>
