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

type Group = Schemas['ProjectGroup']
const props = defineProps<{ all: Schemas['ProjectRole'][]; project: string; groups: Group[]; manage: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const name = useRoleName()
const roleFor = (value: string) => props.all.find((r) => r.name === value)
const roles = computed(() => props.all.map((r) => ({ value: r.name ?? '', label: name(r) })))
const usual = computed(() => props.all.find((r) => r.default)?.name ?? '')
const open = ref(false)
const chosen = ref<Group>()
const removing = ref(false)
const role = ref('')
const selected = ref('')
const options = ref<{ value: string; label: string }[]>([])
const loading = ref(false)
const busy = ref(false)
const error = ref('')
const title = computed(() => t(removing.value ? 'groups.takeRole' : chosen.value ? 'members.change' : 'groups.giveRole'))

const section = useTemplateRef<HTMLElement>('section')
watch(() => props.groups, () => catchFocus(() => section.value?.querySelector('button')))

let latest = 0
async function start(group?: Group, remove = false) {
  if (busy.value) return
  const mine = ++latest
  chosen.value = group
  removing.value = remove
  role.value = group?.role ?? usual.value
  selected.value = error.value = ''
  open.value = true
  loading.value = !group
  if (group) return
  options.value = [{ value: '', label: t('groups.chooseGroup') }]
  try {
    for (let startAt = 0; ; startAt += 100) {
      const { data } = await api.GET('/rest/api/3/group/bulk', { params: { query: { startAt, maxResults: 100 } } })
      if (mine !== latest || !open.value) return
      if (!data?.values) throw new Error()
      for (const g of data.values) {
        if (g.groupId && !props.groups.some((p) => p.groupId === g.groupId)) options.value.push({ value: g.groupId, label: g.name ?? '' })
      }
      if (data.isLast || !data.values.length) break
    }
  } catch {
    if (mine === latest) error.value = 'issue.loadChoicesFailed'
  } finally {
    if (mine === latest) loading.value = false
  }
}

async function save() {
  if (busy.value) return
  error.value = ''
  const groupId = chosen.value?.groupId ?? selected.value
  const id = roleFor(removing.value ? chosen.value!.role : role.value)?.id
  if (!groupId || !id) {
    error.value = groupId ? 'roles.missing' : 'groups.chooseGroup'
    return focusError('#project-group')
  }
  busy.value = true
  const url = '/rest/api/3/project/{projectIdOrKey}/role/{id}'
  const path = { projectIdOrKey: props.project, id }
  try {
    const { response } = removing.value ? await api.DELETE(url, { params: { path, query: { groupId } } })
      : await api.POST(url, { params: { path }, body: { groupId: [groupId] } })
    if (response.ok) {
      open.value = false
      emit('changed')
    } else error.value = response.status === 404 ? 'groups.missing' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section ref="section" class="min-w-0">
    <h2 class="mb-3 text-lg">{{ t('groups.title') }}</h2>
    <p class="mb-3 max-w-prose">{{ t('groups.projectAbout') }}</p>
    <AppButton v-if="manage" @click="start()">{{ t('groups.giveRole') }}</AppButton>
    <ul class="mt-3">
      <li v-for="g in groups" :key="g.groupId" class="flex flex-wrap items-center gap-2 border-t border-hair py-2">
        <p class="min-w-0 grow wrap-anywhere"><bdi :id="`group-${g.groupId}`">{{ g.name }}</bdi> · <bdi>{{ name(roleFor(g.role) ?? { name: g.role }) }}</bdi></p>
        <template v-if="manage">
          <AppButton :aria-describedby="`group-${g.groupId}`" @click="start(g)">{{ t('members.change') }}</AppButton>
          <AppButton :aria-describedby="`group-${g.groupId}`" @click="start(g, true)">{{ t('groups.takeRole') }}</AppButton>
        </template>
      </li>
    </ul>
    <AppDialog v-model:open="open" :title="title" :dirty="!!selected || role !== (chosen?.role ?? usual)">
      <form id="project-group" novalidate @submit.prevent="save">
        <p v-if="chosen" class="mb-3 wrap-anywhere"><bdi>{{ chosen.name }}</bdi></p>
        <LoadingSpinner v-else-if="loading" />
        <FormField v-else :label="t('groups.group')" :error="error === 'groups.chooseGroup' ? t(error) : ''"><SelectInput v-model="selected" dir="auto" :options="options" /></FormField>
        <FormField v-if="!removing" :label="t('members.role')"><SelectInput v-model="role" dir="auto" :options="roles" /></FormField>
        <p role="alert" class="text-accent">{{ error && error !== 'groups.chooseGroup' ? t(error) : '' }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="project-group" :disabled="loading" :variant="removing ? 'danger' : 'primary'">{{ title }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
