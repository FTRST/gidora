<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Doc } from '../richtext/doc'
import { toEditor } from '../richtext/schema'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import type { Option } from './choices'
import CustomControl from './CustomControl.vue'
import { draftFor, encode, peopleField, timeZone, type Custom, type Draft } from './customFields'
import type { Errors, Fields } from './useIssue'

const props = defineProps<{ order: string[]; required: string[]; fields: Custom[]; initial?: Fields; members: Option[]; errors: Errors }>()
const { t, locale } = useI18n()
const expanded = ref(false)
const first = computed(() => props.fields.find(f => !props.required.includes(f.key))?.key)
const rows = computed(() => props.order.map(key => ({ key, f: props.fields.find(f => f.key === key) })))
const initial = props.initial
const changes = ref<Record<string, Draft>>({})
const dirty = computed(() => Object.keys(changes.value).length > 0)
const before = (f: Custom) => draftFor(f, initial?.[f.key])
const draftOf = (f: Custom) => f.key in changes.value ? changes.value[f.key]! : before(f)
const hint = (f: Custom) => f.kind === 'datetime' ? t('custom.timeZone', { zone: timeZone(draftOf(f), initial?.[f.key]) }) : undefined
const locked = (f: Custom) => f.kind === 'textarea' && !toEditor(before(f) as Doc | null)

function update(f: Custom, draft: Draft) {
  if (JSON.stringify(draft) === JSON.stringify(before(f))) delete changes.value[f.key]
  else changes.value[f.key] = draft
}

watch(() => props.members, members => {
  if (initial) return
  for (const f of props.fields) {
    const draft = changes.value[f.key]
    if (peopleField(f) && Array.isArray(draft)) update(f, draft.filter(o => members.some(m => m.value === o.value)))
  }
})
watch(() => props.errors, errors => {
  if (props.fields.some(f => errors[f.key])) expanded.value = true
})

function collect(errors: Errors) {
  const values: Fields = {}
  for (const f of props.fields) {
    if (!(f.key in changes.value)) {
      if (!initial && props.required.includes(f.key)) errors[f.key] = t('screens.missing')
      continue
    }
    const { value, error } = encode(f, changes.value[f.key]!, locale.value, initial?.[f.key])
    if (error) errors[f.key] = t(error)
    else if (props.required.includes(f.key) && (value == null || (typeof value === 'string' && !value.trim()))) errors[f.key] = t('screens.missing')
    else values[f.key] = value
  }
  return values
}
defineExpose({ dirty, collect })
</script>

<template>
  <template v-for="{ key, f } in rows" :key="key">
    <slot v-if="!f" :field="key" />
    <template v-else>
      <AppButton v-if="key === first" class="mb-4" :aria-expanded="expanded" @click="expanded = !expanded">{{ t('custom.more') }}</AppButton>
      <template v-if="expanded || required.includes(key)">
        <p v-if="locked(f)" class="wrap-anywhere"><bdi>{{ f.name }}</bdi> {{ t('custom.locked') }}</p>
        <FormField v-else :label="f.name + (required.includes(key) ? ' *' : '')" :hint="hint(f)" :error="errors[f.key]">
          <CustomControl :field="f" :members="members" :model-value="draftOf(f)"
            @update:model-value="update(f, $event)" />
        </FormField>
      </template>
    </template>
  </template>
</template>
