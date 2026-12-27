<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { catchFocus } from '../app/focus'
import type { Doc } from '../richtext/doc'
import type { Place } from '../richtext/people'
import { toEditor } from '../richtext/schema'
import InlineEdit from '../ui/InlineEdit.vue'
import CustomValue from './CustomValue.vue'
import type { Option } from './choices'
import CustomControl from './CustomControl.vue'
import { draftFor, encode, timeZone, type Custom, type Draft } from './customFields'
import type { Errors, Fields } from './useIssue'

const props = defineProps<{
  required?: boolean; field: Custom; value: unknown; members: Option[]
  /** Where the issue is, for mentions in a long text. */
  place?: Place
  save?: (changed: Partial<Fields>) => Promise<Errors | undefined>
}>()
const { t, locale } = useI18n()
const current = computed(() => draftFor(props.field, props.value))
const long = computed(() => props.field.kind === 'textarea')
const locked = computed(() => long.value && !toEditor(current.value as Doc | null))
const draft = ref<Draft>(null)
const opened = shallowRef<unknown>()
function start() {
  opened.value = props.value
  draft.value = current.value
}
const hint = computed(() => props.field.kind === 'datetime' ? t('custom.timeZone', { zone: timeZone(draft.value, opened.value) }) : undefined)

async function submit() {
  // The editor doesn't show seconds, so saving an untouched time would move it.
  if (props.field.kind === 'datetime' && draft.value && draft.value === draftFor(props.field, opened.value)) return
  const { value, error } = encode(props.field, draft.value, locale.value, opened.value)
  if (error) return t(error)
  if (props.required && value == null) return t('screens.missing')
  const failed = await props.save!({ [props.field.key]: value })
  if (!failed && value === null) void catchFocus(() => document.querySelector<HTMLElement>('[data-show-empty]'))
  if (failed) return t(failed[props.field.key] ? 'issue.refused' : 'issue.saveFailed')
}
</script>

<template>
  <InlineEdit :data-empty="value == null ? true : undefined" :label="field.name + (required ? ' *' : '')" :save="save && !locked ? submit : undefined" :hint="hint" @start="start">
    <template v-if="long" #heading><h2 class="min-h-11 text-lg"><bdi>{{ field.name }}</bdi>{{ required ? ' *' : '' }}</h2></template>
    <CustomValue :field="field" :value="value" />
    <p v-if="locked" class="text-sm text-muted">{{ t('custom.locked') }}</p>
    <template #editor><CustomControl v-model="draft" :field="field" :members="members" :place="place" /></template>
  </InlineEdit>
</template>
