<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { isolate } from '../permissions/schemes'
import { findGroups, findPeople } from '../richtext/people'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import FormField from '../ui/FormField.vue'
import IconButton from '../ui/IconButton.vue'
import SearchInput from '../ui/SearchInput.vue'
import type { Choice, Search } from '../ui/search'
import TextArea from '../ui/TextArea.vue'

// Sends a message about the issue. The answer never says who got it.
const props = defineProps<{ issue: string }>()
type Target = { key: string; id: string; name: string; group: boolean }
const { t } = useI18n()
const open = ref(false)
const busy = ref(false)
const sent = ref(false)
const flags = ref({ assignee: false, reporter: false, watchers: false })
const flagText = { assignee: 'workflow.assignee', reporter: 'workflow.reporter', watchers: 'watch.people' } as const
const targets = ref<Target[]>([])
const picked = ref('')
const text = ref('')
const errors = ref<{ to?: string; text?: string; other?: string }>({})
const root = useTemplateRef<HTMLElement>('root')
const label = ({ name, group }: Pick<Target, 'name' | 'group'>) => (group ? t('access.group', { group: isolate(name) }) : isolate(name))
const dirty = computed(() => !!text.value || targets.value.length > 0 || Object.values(flags.value).some(Boolean))

const search = computed<Search>(() => {
  const place = { issueKey: props.issue }
  const taken = targets.value.map((x) => x.key)
  return async (words, signal) => {
    const [people, groups] = await Promise.all([findPeople(place, words, signal), findGroups(place, words, signal)])
    const found = [...people.map((p) => ({ ...p, group: false })), ...groups.map((g) => ({ ...g, group: true }))]
    return {
      options: found.map((x) => ({ value: (x.group ? 'group:' : 'user:') + x.id, label: label(x), name: x.name })).filter((o) => !taken.includes(o.value)),
      // Each search gives up to 8.
      more: people.length === 8 || groups.length === 8,
    }
  }
})

function start() {
  flags.value = { assignee: false, reporter: false, watchers: false }
  targets.value = []
  picked.value = text.value = ''
  errors.value = {}
  sent.value = false
  open.value = true
}
function add({ value: key, name = '' }: Choice) {
  const [kind, ...id] = key.split(':')
  targets.value.push({ key, id: id.join(':'), name, group: kind === 'group' })
  picked.value = ''
  delete errors.value.to
}
function remove(target: Target) {
  targets.value = targets.value.filter((x) => x !== target)
  void catchFocus(() => root.value?.querySelector<HTMLElement>('[role=combobox]'))
}

async function send() {
  if (busy.value) return
  const message = text.value.trim()
  const wrong: typeof errors.value = {}
  if (!targets.value.length && !Object.values(flags.value).some(Boolean)) wrong.to = 'tell.nobody'
  if (!message || [...message].length > 1000 || message.includes('\0')) wrong.text = 'tell.badMessage'
  errors.value = wrong
  if (wrong.to || wrong.text) return focusError('#tell')
  busy.value = true
  try {
    const { error, response } = await api.POST('/rest/api/3/issue/{issueIdOrKey}/notify', {
      params: { path: { issueIdOrKey: props.issue } },
      body: {
        textBody: message,
        to: { ...flags.value, users: targets.value.filter((x) => !x.group).map((x) => ({ accountId: x.id })), groupIds: targets.value.filter((x) => x.group).map((x) => x.id) },
      },
    })
    if (response.ok) {
      open.value = false
      sent.value = true
    } else if (response.status === 429) errors.value = { other: 'tell.tooMany' }
    else if ((error as Schemas['ErrorCollection'] | undefined)?.errors?.to) errors.value = { to: 'tell.wrong' }
    else errors.value = { other: 'issue.saveFailed' }
  } catch {
    errors.value = { other: 'issue.saveFailed' }
  } finally {
    busy.value = false
  }
  if (errors.value.to) void focusError('#tell')
}
</script>

<template>
  <AppButton @click="start">{{ t('automation.notify') }}</AppButton>
  <p role="status" class="basis-full empty:hidden">{{ sent ? t('tell.sent') : '' }}</p>
  <AppDialog v-model:open="open" :title="t('automation.notify')" :dirty="dirty">
    <form id="tell" ref="root" novalidate class="min-w-0 wrap-anywhere" @submit.prevent="send">
      <p class="mb-3">{{ t('tell.hint') }}</p>
      <CheckBox v-for="(message, key) in flagText" :key="key" v-model="flags[key]" :label="t(message)" />
      <FormField :label="t('automation.recipients')" :error="errors.to && t(errors.to)">
        <SearchInput v-model="picked" people :search="search" @choose="add" />
      </FormField>
      <ul v-if="targets.length" class="mb-3">
        <li v-for="target in targets" :key="target.key" class="flex items-center gap-2">
          <bdi class="min-w-0 grow">{{ label(target) }}</bdi>
          <IconButton icon="close" :label="t('custom.remove', { name: label(target) })" @click="remove(target)" />
        </li>
      </ul>
      <FormField :label="t('automation.message')" :error="errors.text && t(errors.text)"><TextArea v-model="text" /></FormField>
    </form>
    <template #footer="{ close }">
      <p role="alert" class="grow font-bold text-accent wrap-anywhere">{{ errors.other && t(errors.other) }}</p>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton type="submit" form="tell" variant="primary">{{ t('tell.send') }}</AppButton>
    </template>
  </AppDialog>
</template>
