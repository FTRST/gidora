<script setup lang="ts">
import { computed, onMounted, ref, useId, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { catchFocus, focusError } from '../app/focus'
import { useRoleName } from '../issues/names'
import PersonPicker from '../permissions/PersonPicker.vue'
import { usePermissionNames } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import IconButton from '../ui/IconButton.vue'
import SearchInput from '../ui/SearchInput.vue'
import SelectInput from '../ui/SelectInput.vue'
import { unchosen } from '../ui/search'
import { maxNames, names, permissionKeys, useRuleText, type Choice, type Named, type Rules } from './rules'

// Who can make a move. Nested groups, which only the API can make, are kept as they are.
const props = defineProps<{ named: Named }>()
const rules = defineModel<Rules>({ required: true })
/** The kind of a rule that is being added. */
const kind = defineModel<string>('kind', { required: true })
const emit = defineEmits<{ person: [id: string, name: string] }>()
const { t, n } = useI18n()
const roleName = useRoleName()
const permission = usePermissionNames()
const text = useRuleText(() => props.named)
const hint = useId()
const root = useTemplateRef<HTMLElement>('root')
const target = ref('')
const personName = ref<string>()
const kindError = ref('')
const targetError = ref('')
const message = ref('')

const kinds = computed(() => [
  { value: '', label: t('rules.chooseKind') },
  { value: 'roleIds', label: t('members.role') },
  { value: 'groupIds', label: t('groups.group') },
  { value: 'accountIds', label: t('members.person') },
  { value: 'permissionKeys', label: t('rules.withPermission') },
  { value: 'accountIds:allow-assignee', label: t('workflow.assignee') },
  { value: 'accountIds:allow-reporter', label: t('workflow.reporter') },
])
const targets: Record<string, { label: string; choose: string; options: () => { value: string; label: string }[] }> = {
  roleIds: { label: 'members.role', choose: 'schemes.chooseRole', options: () => props.named.roles.map((r) => ({ value: String(r.id), label: roleName(r) })) },
  groupIds: { label: 'groups.group', choose: 'groups.chooseGroup', options: () => props.named.groups.map((g) => ({ value: g.groupId, label: g.name })) },
  permissionKeys: { label: 'rules.withPermission', choose: 'rules.choosePermission', options: () => permissionKeys.map((value) => ({ value, label: permission(value) })) },
}
const list = computed(() => targets[kind.value])
const entries = computed(() => rules.value.rows.length + rules.value.groups.length)
const total = computed(() => rules.value.rows.flat().length + rules.value.groups.flatMap(names).length)

watch(kind, () => { target.value = kindError.value = targetError.value = '' })
watch(target, () => { kindError.value = targetError.value = '' })
onMounted(() => { kind.value = '' })

function add() {
  if (unchosen(root.value)) return
  message.value = kindError.value = targetError.value = ''
  const fixed = kind.value.includes(':')
  const choice: Choice = fixed ? kind.value : `${kind.value}:${target.value}`
  const wrong = rules.value.rows.some((r) => r.length === 1 && r[0] === choice) ? t('rules.taken')
    : total.value >= maxNames ? t('rules.full', { max: n(maxNames) }) : ''
  if (!kind.value) kindError.value = t('rules.chooseKind')
  else if (fixed) kindError.value = wrong
  else targetError.value = target.value ? wrong : t(list.value?.choose ?? 'groups.choose')
  if (kindError.value || targetError.value) return focusError(root.value)
  if (kind.value === 'accountIds') emit('person', target.value, personName.value ?? '')
  rules.value = { ...rules.value, rows: [...rules.value.rows, [choice]] }
  kind.value = ''
  message.value = t('rules.added', { rule: text.choice(choice) })
}

function remove(rule: string, change: Partial<Rules>) {
  rules.value = { ...rules.value, ...change }
  message.value = t('rules.removed', { rule })
  void catchFocus(() => root.value?.querySelector<HTMLElement>('[data-new] select'))
}

/** Refuses to go on while a chosen rule hasn't been added. Losing it could leave the move open. */
function unfinished() {
  if (!kind.value) return false
  kindError.value = t('rules.pending')
  return true
}
defineExpose({ unfinished })
</script>

<template>
  <fieldset ref="root" class="mt-4 min-w-0 wrap-anywhere" :aria-describedby="hint">
    <legend class="font-bold">{{ t('workflow.who') }}</legend>
    <p :id="hint" class="mb-3 text-sm text-muted">{{ t('workflow.whoHint') }}</p>
    <FormField v-if="entries > 1" :label="t('rules.match')">
      <SelectInput :model-value="rules.operation" :options="[{ value: 'ANY', label: t('rules.any') }, { value: 'ALL', label: t('rules.all') }]"
        @update:model-value="rules = { ...rules, operation: $event === 'ALL' ? 'ALL' : 'ANY' }" />
    </FormField>
    <ul v-if="entries" class="mb-3 border-b border-hair">
      <li v-for="(row, n) in rules.rows" :key="n" class="flex items-center gap-2 border-t border-hair">
        <span class="min-w-0 grow">{{ text.row(row) }}</span>
        <IconButton icon="close" :label="t('rules.remove', { rule: text.row(row) })" @click="remove(text.row(row), { rows: rules.rows.toSpliced(n, 1) })" />
      </li>
      <li v-for="(group, n) in rules.groups" :key="n" class="flex items-center gap-2 border-t border-hair">
        <span class="min-w-0 grow py-2">{{ text.tree(group) }} <span class="block text-sm text-muted">{{ t('rules.nested') }}</span></span>
        <IconButton icon="close" :label="t('rules.remove', { rule: text.tree(group) })" @click="remove(text.tree(group), { groups: rules.groups.toSpliced(n, 1) })" />
      </li>
    </ul>
    <FormRow data-new>
      <FormField :label="t('rules.kind')" :error="kindError"><SelectInput v-model="kind" :options="kinds" /></FormField>
      <PersonPicker v-if="kind === 'accountIds'" v-model="target" v-model:name="personName" :error="targetError" />
      <FormField v-else-if="list" :key="kind" :label="t(list.label)" :error="targetError">
        <SearchInput v-if="kind === 'groupIds'" v-model="target" :options="list.options()" />
        <SelectInput v-else v-model="target" dir="auto" :options="[{ value: '', label: t(list.choose) }, ...list.options()]" />
      </FormField>
      <FormActions><AppButton @click="add">{{ t('rules.add') }}</AppButton></FormActions>
    </FormRow>
    <p role="status" class="text-sm">{{ message }}</p>
  </fieldset>
</template>
