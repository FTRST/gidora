<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import RichTextEditor from '../richtext/RichTextEditor.vue'
import type { Doc } from '../richtext/doc'
import type { Place } from '../richtext/people'
import IconButton from '../ui/IconButton.vue'
import DateTimeInput from '../ui/DateTimeInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'
import type { Option } from './choices'
import { peopleField, type Custom, type Draft } from './customFields'

// With a place, a long text offers the people there to mention, as the description does.
const props = defineProps<{ field: Custom; members: Option[]; place?: Place }>()
const model = defineModel<Draft>({ required: true })
const { t } = useI18n()
const root = ref<HTMLElement>()
const multi = computed(() => props.field.kind.startsWith('multi'))
const selected = computed(() => Array.isArray(model.value) ? model.value : [])
const available = computed(() => peopleField(props.field) ? props.members : props.field.options)
const options = computed(() => {
  const blank = { value: '', label: t(multi.value ? 'custom.add' : 'issue.none') }
  if (multi.value) return [blank, ...available.value.filter(o => !selected.value.some(s => s.value === o.value))]
  const old = selected.value[0]
  const missing = old && !available.value.some(o => o.value === old.value)
  return [blank, ...(missing ? [{ ...old, disabled: true }] : []), ...available.value]
})

function choose(id: string) {
  const item = available.value.find(o => o.value === id)
  if (!multi.value) model.value = item ? [item] : []
  else if (item) model.value = [...selected.value, item]
}

function remove(id: string) {
  model.value = selected.value.filter(o => o.value !== id)
  root.value?.querySelector('select')?.focus()
  root.value?.dispatchEvent(new Event('input', { bubbles: true }))
}
</script>

<template>
  <RichTextEditor v-if="field.kind === 'textarea'" :model-value="model as Doc | null" :place="place" @update:model-value="model = $event" />
  <div v-else-if="Array.isArray(model)" ref="root" class="min-w-0">
    <SelectInput dir="auto" :model-value="multi ? '' : selected[0]?.value ?? ''" :options="options" @update:model-value="choose" />
    <ul v-if="multi && selected.length">
      <li v-for="item in selected" :key="item.value" class="flex items-center">
        <bdi class="min-w-0 grow wrap-anywhere">{{ item.label }}</bdi>
        <IconButton icon="close" :label="t('custom.remove', { name: item.label })" @click="remove(item.value)" />
      </li>
    </ul>
  </div>
  <DateTimeInput v-else-if="field.kind === 'datetime'" :model-value="model as string" @update:model-value="model = $event" />
  <TextInput v-else :type="field.kind === 'datepicker' ? 'date' : 'text'" dir="auto" autocomplete="off"
    :model-value="model as string" @update:model-value="model = $event" />
</template>
