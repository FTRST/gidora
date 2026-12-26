<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { catchFocus, focusError } from '../app/focus'
import { useRoleName } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import TextInput from '../ui/TextInput.vue'

type Member = Schemas['ProjectMember']
const props = defineProps<{ all: Schemas['ProjectRole'][]; project: string; lead?: string; members: Member[]; manage: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const name = useRoleName()
const roles = computed(() => props.all.map(r => ({ value: r.name ?? '', label: name(r) })))
const usual = computed(() => props.all.find(r => r.default)?.name ?? '')
const roleFor = (value: string) => props.all.find(r => r.name === value)
/** Someone who only has a role through a group can still get one of their own. */
const direct = computed(() => props.members.filter(m => m.role))
const open = ref(false)
const chosen = ref<Member>()
const removing = ref(false)
const role = ref('')
const selected = ref('')
const entered = ref('')
const options = ref<{ value: string; label: string }[]>([])
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const dirty = computed(() => !!(entered.value || selected.value || role.value !== (chosen.value?.role ?? usual.value)))
const title = computed(() => t(removing.value ? 'members.remove' : chosen.value ? 'members.change' : 'members.add'))

const section = useTemplateRef<HTMLElement>('section')
// The buttons of someone who was removed are gone.
watch(() => props.members, () => catchFocus(() => section.value?.querySelector('button')))

let latest = 0
async function start(member?: Member, remove = false) {
  if (busy.value) return
  const mine = ++latest
  loading.value = !member
  chosen.value = member
  removing.value = remove
  role.value = member?.role ?? usual.value
  selected.value = entered.value = error.value = ''
  open.value = true
  if (member) return
  options.value = [{ value: '', label: t('members.byId') }]
  try {
    for (let startAt = 0; ; startAt += 100) {
      const { data } = await api.GET('/rest/api/3/users/search', { params: { query: { startAt, maxResults: 100 } } })
      if (mine !== latest || !open.value) return
      if (!data) {
        error.value = 'issue.loadChoicesFailed'
        break
      }
      for (const u of data) {
        if (u.active && u.accountId && !direct.value.some(m => m.accountId === u.accountId)) options.value.push({ value: u.accountId, label: u.emailAddress ? `${u.displayName} (${u.emailAddress})` : u.displayName ?? u.accountId })
      }
      if (data.length < 100) break
    }
  } catch {
    if (mine === latest) error.value = 'issue.loadChoicesFailed'
  } finally {
    if (mine === latest) loading.value = false
  }
}

async function save() {
  if (busy.value) return
  const accountId = chosen.value?.accountId ?? (selected.value || entered.value.trim())
  if (!accountId || (!chosen.value && direct.value.some(m => m.accountId === accountId))) {
    error.value = 'members.invalid'
    return focusError('#member')
  }
  busy.value = true
  const path = { projectIdOrKey: props.project, accountId }
  const url = '/rest/gidora/1/project/{projectIdOrKey}/member/{accountId}'
  try {
    const id = roleFor(role.value)?.id
    if (!removing.value && !id) {
      error.value = 'roles.missing'
      return
    }
    const { response } = removing.value ? await api.DELETE(url, { params: { path } })
      : await api.POST('/rest/api/3/project/{projectIdOrKey}/role/{id}', {
        params: { path: { projectIdOrKey: props.project, id: id! } }, body: { user: [accountId] },
      })
    if (response.ok) {
      open.value = false
      emit('changed')
    } else error.value = response.status === 404 ? 'members.invalid' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
  if (error.value) void focusError('#member')
}
</script>

<template>
  <section ref="section" class="min-w-0">
    <h2 class="mb-3 text-lg">{{ t('members.title') }}</h2>
    <AppButton v-if="manage" @click="start()">{{ t('members.add') }}</AppButton>
    <ul class="mt-3">
      <li v-for="m in members" :key="m.accountId" class="flex flex-wrap items-center gap-2 border-t border-hair py-2">
        <p class="min-w-0 grow wrap-anywhere"><bdi :id="`member-${m.accountId}`">{{ m.displayName }}</bdi><template v-if="m.role"> · <bdi>{{ name(roleFor(m.role) ?? { name: m.role }) }}</bdi></template> <span v-if="!m.active">{{ t('people.inactive') }}</span>
          <span v-for="g in m.groups" :key="g.groupId" class="block text-muted">{{ t('members.through', { role: `\u2068${name(roleFor(g.role) ?? { name: g.role })}\u2069`, group: `\u2068${g.name}\u2069` }) }}</span></p>
        <template v-if="manage && m.role && m.accountId !== lead">
          <AppButton :aria-describedby="`member-${m.accountId}`" @click="start(m)">{{ t('members.change') }}</AppButton>
          <AppButton :aria-describedby="`member-${m.accountId}`" @click="start(m, true)">{{ t('members.remove') }}</AppButton>
        </template>
      </li>
    </ul>
    <AppDialog v-model:open="open" :dirty="dirty" :title="title">
      <form id="member" @submit.prevent="save">
        <p v-if="chosen" class="mb-3 wrap-anywhere"><bdi>{{ chosen.displayName }}</bdi></p>
        <LoadingSpinner v-else-if="loading" />
        <template v-else>
          <FormField :label="t('members.person')"><SelectInput v-model="selected" :options="options" dir="auto" /></FormField>
          <FormField v-if="!selected" :label="t('members.id')" :error="error === 'members.invalid' ? t(error) : ''"><TextInput v-model="entered" dir="ltr" /></FormField>
        </template>
        <FormField v-if="!removing" :label="t('members.role')"><SelectInput v-model="role" dir="auto" :options="roles" /></FormField>
        <p role="alert" class="text-accent">{{ error && (chosen || selected || error !== 'members.invalid') ? t(error) : '' }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="member" :disabled="loading" :variant="removing ? 'danger' : 'primary'">{{ title }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
