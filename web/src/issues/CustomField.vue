<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { catchFocus } from '../app/focus'
import { useDates } from '../app/dates'
import RichText from '../richtext/RichText'
import type { Doc } from '../richtext/doc'
import { toEditor } from '../richtext/schema'
import InlineEdit from '../ui/InlineEdit.vue'
import type { Option } from './choices'
import CustomControl from './CustomControl.vue'
import { draftFor, encode, type Custom, type Draft } from './customFields'
import type { Errors, Fields } from './useIssue'

const props = defineProps<{
  field: Custom; value: unknown; members: Option[]
  save?: (changed: Partial<Fields>) => Promise<Errors | undefined>
}>()
const { t, locale } = useI18n()
const { formatDate } = useDates()
const current = computed(() => draftFor(props.field, props.value))
const long = computed(() => props.field.kind === 'textarea')
const locked = computed(() => long.value && !toEditor(current.value as Doc | null))
const draft = ref<Draft>(null)
const text = computed(() => {
  const value = String(props.value)
  if (props.field.kind === 'datepicker') return formatDate(value)
  if (props.field.kind === 'float') {
    const format = new Intl.NumberFormat(locale.value, { maximumSignificantDigits: 15 })
    // Intl accepts exact decimal strings, though the ES2023 types omit them.
    return format.format(value as unknown as number)
  }
  return value
})

async function submit() {
  const { value, error } = encode(props.field, draft.value, locale.value)
  if (error) return t(error)
  const failed = await props.save!({ [props.field.key]: value })
  if (!failed && value === null) void catchFocus(() => document.querySelector<HTMLElement>('[data-show-empty]'))
  if (failed) return t(failed[props.field.key] ? 'issue.refused' : 'issue.saveFailed')
}
</script>

<template>
  <InlineEdit :data-empty="value == null ? true : undefined" :label="field.name" :save="save && !locked ? submit : undefined" @start="draft = current">
    <template v-if="long" #heading><h2 class="min-h-11 text-lg"><bdi>{{ field.name }}</bdi></h2></template>
    <span v-if="value == null" class="text-muted">{{ t('issue.none') }}</span>
    <RichText v-else-if="long" :doc="current as Doc" />
    <span v-else-if="Array.isArray(current)" class="flex min-w-0 flex-wrap gap-1">
      <bdi v-for="o in current" :key="o.value" class="min-w-0 rounded bg-tag px-2">{{ o.label }}</bdi>
    </span>
    <bdi v-else class="whitespace-pre-wrap">{{ text }}</bdi>
    <p v-if="locked" class="text-sm text-muted">{{ t('custom.locked') }}</p>
    <template #editor><CustomControl v-model="draft" :field="field" :members="members" /></template>
  </InlineEdit>
</template>
