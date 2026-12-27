<script setup lang="ts">
import { useI18n } from 'vue-i18n'

// What the server says about a rule, which is always in English.
defineProps<{ text?: string }>()
const { t } = useI18n()
</script>

<template>
  <p v-if="text">{{ t('automation.english') }} <bdi lang="en">{{ text }}</bdi></p>
</template>
