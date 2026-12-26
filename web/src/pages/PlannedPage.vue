<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import EmptyState from '../ui/EmptyState.vue'
import PageHeader from '../ui/PageHeader.vue'
// Holds a place in the navigation until the page is built.
const { t } = useI18n()
const route = useRoute()
</script>

<template>
  <PageHeader :title="t(route.meta.title)" />
  <EmptyState :title="t('planned.title')" :text="t('planned.text')" />
</template>
