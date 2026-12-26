<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDates } from '../app/dates'
import RichText from '../richtext/RichText'
import type { Doc } from '../richtext/doc'
import { draftFor, type Custom } from './customFields'

const props = defineProps<{ field: Custom; value: unknown }>()
const { t, locale } = useI18n()
const { formatDate, formatTime } = useDates()
const current = computed(() => draftFor(props.field, props.value))
const text = computed(() => {
  const value = String(props.value)
  if (props.field.kind === 'datepicker') return formatDate(value)
  if (props.field.kind === 'datetime') return formatTime(value)
  if (props.field.kind === 'float') {
    const format = new Intl.NumberFormat(locale.value, { maximumSignificantDigits: 15 })
    // Intl accepts exact decimal strings, though the ES2023 types omit them.
    return format.format(value as unknown as number)
  }
  return value
})
</script>

<template>
  <span v-if="value == null" class="text-muted">{{ t('issue.none') }}</span>
  <RichText v-else-if="field.kind === 'textarea'" :doc="current as Doc" />
  <span v-else-if="Array.isArray(current)" class="flex min-w-0 flex-wrap gap-1">
    <bdi v-for="o in current" :key="o.value" class="min-w-0 rounded bg-tag px-2">{{ o.label }}</bdi>
  </span>
  <bdi v-else class="whitespace-pre-wrap">{{ text }}</bdi>
</template>
