<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Doc } from '../richtext/doc'
import { toEditor } from '../richtext/schema'
import AppButton from '../ui/AppButton.vue'
import FormField from '../ui/FormField.vue'
import type { Option } from './choices'
import CustomControl from './CustomControl.vue'
import { draftFor, encode, peopleField, type Custom, type Draft } from './customFields'
import type { Errors, Fields } from './useIssue'

const props = defineProps<{ fields: Custom[]; initial?: Fields; members: Option[]; errors: Errors }>()
const { t, locale } = useI18n()
const expanded = ref(false)
const initial = props.initial
const changes = ref<Record<string, Draft>>({})
const dirty = computed(() => Object.keys(changes.value).length > 0)
const before = (f: Custom) => draftFor(f, initial?.[f.key])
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
    if (!Object.hasOwn(changes.value, f.key)) continue
    const { value, error } = encode(f, changes.value[f.key]!, locale.value)
    if (error) errors[f.key] = t(error)
    else values[f.key] = value
  }
  return values
}
defineExpose({ dirty, collect })
</script>

<template>
  <div v-if="fields.length" class="min-w-0">
    <AppButton :aria-expanded="expanded" @click="expanded = !expanded">{{ t('custom.more') }}</AppButton>
    <div v-if="expanded" class="mt-4">
      <template v-for="f in fields" :key="f.key">
        <p v-if="locked(f)" class="wrap-anywhere"><bdi>{{ f.name }}</bdi> {{ t('custom.locked') }}</p>
        <FormField v-else :label="f.name" :error="errors[f.key]">
          <CustomControl :field="f" :members="members" :model-value="Object.hasOwn(changes, f.key) ? changes[f.key]! : before(f)"
            @update:model-value="update(f, $event)" />
        </FormField>
      </template>
    </div>
  </div>
</template>
