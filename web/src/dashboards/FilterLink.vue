<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { isolate } from '../permissions/schemes'

// Goes on to the search page, with the filter if there is one.
defineProps<{ filter?: { id: string; name: string }; to: object }>()
const { t } = useI18n()
</script>

<template>
  <RouterLink :to="filter ? `/search?filter=${filter.id}` : to" class="mt-2 inline-flex min-h-11 items-center font-bold text-accent underline">
    <span class="min-w-0">{{ filter ? t('dashboard.fromFilter', { name: isolate(filter.name) }) : t('dashboard.search') }}</span>
  </RouterLink>
</template>
