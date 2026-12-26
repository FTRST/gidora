<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import PageHeader from '../ui/PageHeader.vue'
const { t } = useI18n()
</script>

<template>
  <PageHeader :title="t('nav.home')" />
  <div class="grid max-w-prose gap-4">
    <p class="text-lg">{{ t('home.summary') }}</p>
    <p>{{ t('home.status') }}</p>
    <p>
      <a class="text-accent underline hover:text-accent-hover" href="https://github.com/occupysaas/gidora/issues/new?template=interface-feedback.yml">{{ t('home.feedback') }}</a>
    </p>
  </div>
</template>
