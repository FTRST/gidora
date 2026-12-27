<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { focusError } from '../app/focus'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import { unchosen } from '../ui/search'
import TextInput from '../ui/TextInput.vue'
import ActionEditor from './ActionEditor.vue'
import type { Action, ActionNames } from './actions'
import type { Move, Status } from './graph'
import RuleEditor from './RuleEditor.vue'
import { read, write, type Named } from './rules'

const props = defineProps<{ statuses: Status[]; screens: { id: string; name: string }[]; named: Named & ActionNames }>()
const emit = defineEmits<{ apply: [move: Move]; person: [id: string, name: string]; options: [field: string, options: NonNullable<ActionNames['fields'][number]['options']>] }>()
const { t } = useI18n()
const display = useNames()
const open = ref(false)
const original = ref<Move>()
const screenId = ref('')
const name = ref('')
const any = ref(false)
const sources = ref<Record<string, boolean>>({})
const rules = ref(read())
const kind = ref('')
const actions = ref<Action[]>([])
const acting = ref(false)
const editor = useTemplateRef('editor')
const actionEditor = useTemplateRef('actionEditor')
const opened = ref(0)
const changed = computed(() => JSON.stringify(rules.value) !== JSON.stringify(read(original.value?.conditions)))
const changedActions = computed(() => JSON.stringify(actions.value) !== JSON.stringify(original.value?.actions ?? []))
const attempted = ref(false)
const target = computed(() => props.statuses.find(s => s.id === original.value?.toStatusReference))
const options = computed(() => props.statuses.filter(s => s.id !== target.value?.id))
const selected = computed(() => options.value.filter(s => sources.value[s.id]))
const invalid = computed(() => !name.value.trim() || [...name.value.trim()].length > 255)
const initial = computed(() => original.value?.type === 'INITIAL')
const dirty = computed(() => screenId.value !== (original.value?.screenId ?? '') || name.value !== original.value?.name || any.value !== (original.value?.type === 'GLOBAL') ||
  changed.value || !!kind.value || changedActions.value || acting.value || options.value.some(s => !!sources.value[s.id] !== original.value?.links.some(l => l.fromStatusReference === s.id)))

function show(move: Move) {
  original.value = move
  screenId.value = move.screenId ?? ''
  name.value = move.name
  any.value = move.type === 'GLOBAL'
  sources.value = Object.fromEntries(move.links.map(l => [l.fromStatusReference, true]))
  rules.value = read(move.conditions)
  kind.value = ''
  actions.value = move.actions ?? []
  acting.value = false
  opened.value++
  attempted.value = false
  open.value = true
}
defineExpose({ show })

function apply() {
  if (unchosen('dialog[open]')) return
  attempted.value = true
  const unfinished = [editor.value?.unfinished(), actionEditor.value?.unfinished()]
  if (unfinished.includes(true) || invalid.value) return focusError('dialog[open]')
  if (!initial.value && !any.value && !selected.value.length) return
  emit('apply', {
    ...original.value!, name: name.value.trim(),
    type: initial.value ? 'INITIAL' : any.value ? 'GLOBAL' : 'DIRECTED',
    links: any.value || initial.value ? [] : selected.value.map(s => ({ fromStatusReference: s.id })),
    // Rules that nobody touched stay as they came.
    conditions: changed.value ? write(rules.value) : original.value!.conditions, screenId: screenId.value || undefined,
    actions: actions.value.length ? actions.value : undefined,
  })
  open.value = false
}
</script>

<template>
  <AppDialog v-model:open="open" :dirty="dirty" :title="t('workflow.editMove')">
    <p class="mb-3 wrap-anywhere">{{ t('workflow.target') }} <bdi>{{ display('status', target?.name) }}</bdi></p>
    <FormField :label="t('workflow.moveName')" :error="attempted && invalid ? t('workflow.invalidMove') : ''"><TextInput v-model="name" dir="auto" /></FormField>
    <fieldset v-if="!initial" class="min-w-0">
      <legend class="font-bold">{{ t('workflow.sources') }}</legend>
      <CheckBox v-model="any" :label="t('workflow.any')" />
      <template v-if="!any">
        <CheckBox v-for="s in options" :key="s.id" :model-value="!!sources[s.id]" @update:model-value="sources[s.id] = $event" :label="'\u2068' + display('status', s.name) + '\u2069'" />
        <p v-if="attempted && !selected.length" role="alert" class="text-accent">{{ t('workflow.needSource') }}</p>
      </template>
    </fieldset>
    <RuleEditor v-if="!initial" ref="editor" :key="opened" v-model="rules" v-model:kind="kind" :named="named" @person="(id, name) => emit('person', id, name)" />
    <FormField v-if="!initial" :label="t('workflow.screen')">
      <SearchInput v-model="screenId" :options="[{ value: '', label: t('workflow.noScreen') }, ...screens.map(s => ({ value: s.id, label: s.name }))]" />
    </FormField>
    <ActionEditor ref="actionEditor" :key="opened" v-model="actions" v-model:busy="acting" :names="named" :initial="initial"
      @person="(id, name) => emit('person', id, name)" @options="(field, options) => emit('options', field, options)" />
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="primary" @click="apply">{{ t('workflow.apply') }}</AppButton>
    </template>
  </AppDialog>
</template>
