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
import { useShareName, type Share } from './share'

// Each change is saved at once, like the groups of a project.
const props = defineProps<{ filter?: Pick<Schemas['Filter'], 'id' | 'name'> }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ changed: [id: string, shares: Share[]] }>()
const { t } = useI18n()
const roleName = useRoleName()
const shareName = useShareName()
type Option = { value: string; label: string }
const shares = ref<Share[]>([])
const kind = ref('project')
const place = ref('')
const role = ref('')
const projects = ref<Option[]>([])
const groups = ref<Option[]>([])
const roles = ref<Option[]>([])
const loading = ref(false)
const failed = ref(false)
const busy = ref(false)
const placeError = ref('')
const roleError = ref('')
const error = ref('')
const everyone = computed(() => shares.value.some((s) => s.type === 'loggedin'))
const kinds = computed(() => [
  { value: 'project', label: t('issue.project') }, { value: 'projectRole', label: t('members.role') },
  { value: 'group', label: t('groups.group') }, { value: 'authenticated', label: t('filter.everyone') },
])
const root = useTemplateRef<HTMLElement>('root')
watch(kind, () => { place.value = role.value = placeError.value = roleError.value = error.value = '' })

async function allPages<T>(read: (startAt: number) => Promise<{ data?: { values?: T[]; isLast?: boolean } }>) {
  const all: T[] = []
  for (;;) {
    const { data } = await read(all.length)
    if (!data?.values) throw new Error()
    all.push(...data.values)
    if (data.isLast || !data.values.length) return all
  }
}

let latest = 0
async function load() {
  const mine = ++latest
  loading.value = true
  failed.value = false
  const path = { id: Number(props.filter?.id) }
  try {
    const [list, everyProject, everyGroup, everyRole] = await Promise.all([
      api.GET('/rest/api/3/filter/{id}/permission', { params: { path } }),
      allPages((startAt) => api.GET('/rest/api/3/project/search', { params: { query: { startAt, maxResults: 50, orderBy: 'name' } } })),
      allPages((startAt) => api.GET('/rest/api/3/group/bulk', { params: { query: { startAt, maxResults: 50 } } })),
      api.GET('/rest/api/3/role'),
    ])
    if (mine !== latest) return
    if (!list.data || !everyRole.data) throw new Error()
    shares.value = list.data
    projects.value = [{ value: '', label: t('issue.chooseProject') }, ...everyProject.map((p) => ({ value: p.id ?? '', label: `${p.name} (${p.key})` }))]
    groups.value = [{ value: '', label: t('groups.chooseGroup') }, ...everyGroup.map((g) => ({ value: g.groupId ?? '', label: g.name ?? '' }))]
    roles.value = [{ value: '', label: t('filter.chooseRole') }, ...everyRole.data.map((r) => ({ value: String(r.id), label: roleName(r) }))]
  } catch {
    if (mine === latest) failed.value = true
  } finally {
    if (mine === latest) loading.value = false
  }
}
watch(open, (now) => {
  if (!now) return
  shares.value = []
  kind.value = 'project'
  place.value = role.value = placeError.value = roleError.value = error.value = ''
  void load()
})

const stay = () => catchFocus(() => root.value?.querySelector<HTMLElement>('select, button'))

async function change(send: (id: number) => Promise<{ data?: Share[]; response: Response }>) {
  if (busy.value) return
  const id = props.filter?.id ?? ''
  // The dialog can show another filter by the time the answer comes.
  const here = () => open.value && props.filter?.id === id
  busy.value = true
  error.value = ''
  try {
    const { data, response } = await send(Number(id))
    if (!response.ok || !data) throw new Error()
    emit('changed', id, data)
    if (!here()) return
    shares.value = data
    place.value = role.value = ''
    void stay()
  } catch {
    if (here()) error.value = t('filter.shareFailed')
  } finally {
    busy.value = false
  }
}

function add() {
  placeError.value = place.value || kind.value === 'authenticated' ? '' : t(kind.value === 'group' ? 'groups.chooseGroup' : 'issue.chooseProject')
  roleError.value = role.value || kind.value !== 'projectRole' ? '' : t('filter.chooseRole')
  if (placeError.value || roleError.value) return focusError('#share-filter')
  const type = kind.value as Schemas['SharePermissionInputBean']['type']
  const body = type === 'group' ? { type, groupId: place.value }
    : type === 'authenticated' ? { type }
      : { type, projectId: place.value, ...(role.value && { projectRoleId: role.value }) }
  return change((id) => api.POST('/rest/api/3/filter/{id}/permission', { params: { path: { id } }, body }))
}

const stop = (entry: Share) => change(async (id) => {
  const left = shares.value.filter((s) => s.id !== entry.id)
  const { response } = await api.DELETE('/rest/api/3/filter/{id}/permission/{permissionId}', { params: { path: { id, permissionId: entry.id! } } })
  // Someone may have removed it on another page.
  if (response.ok || response.status === 404) return { data: left, response: new Response() }
  return { response }
})
</script>

<template>
  <AppDialog v-model:open="open" :title="t('filter.shareTitle')" :dirty="!!place || !!role">
    <div v-if="open" ref="root" class="grid grid-cols-1 gap-4 wrap-anywhere">
      <p><bdi class="font-bold">{{ filter?.name }}</bdi></p>
      <p>{{ t('filter.shareWarning') }}</p>
      <LoadingSpinner v-if="loading" />
      <p v-else-if="failed" role="alert">{{ t('error.title') }} <AppButton @click="load">{{ t('error.retry') }}</AppButton></p>
      <template v-else>
        <section aria-labelledby="shared-with">
          <h3 id="shared-with" class="font-bold">{{ t('filter.sharedWith') }}</h3>
          <p v-if="!shares.length">{{ t('filter.notShared') }}</p>
          <ul>
            <li v-for="s in shares" :key="s.id" class="flex flex-wrap items-center gap-2 border-t border-hair py-2">
              <span :id="`share-${s.id}`" class="min-w-0 grow">{{ shareName(s) }}</span>
              <AppButton :aria-describedby="`share-${s.id}`" @click="stop(s)">{{ t('filter.stop') }}</AppButton>
            </li>
          </ul>
        </section>
        <p v-if="everyone">{{ t('filter.onlyEveryone') }}</p>
        <form v-else id="share-filter" novalidate @submit.prevent="add">
          <FormField :label="t('filter.shareWith')" :hint="kind === 'authenticated' && shares.length ? t('filter.replaces') : undefined"><SelectInput v-model="kind" :options="kinds" /></FormField>
          <FormField v-if="kind === 'group'" :label="t('groups.group')" :error="placeError"><SelectInput v-model="place" dir="auto" :options="groups" /></FormField>
          <FormField v-else-if="kind !== 'authenticated'" :label="t('issue.project')" :error="placeError"><SelectInput v-model="place" dir="auto" :options="projects" /></FormField>
          <FormField v-if="kind === 'projectRole'" :label="t('members.role')" :error="roleError"><SelectInput v-model="role" dir="auto" :options="roles" /></FormField>
        </form>
      </template>
      <p role="alert" class="text-accent">{{ error }}</p>
    </div>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.close') }}</AppButton>
      <AppButton v-if="!everyone && !loading && !failed" type="submit" form="share-filter" variant="primary">{{ t('filter.share') }}</AppButton>
    </template>
  </AppDialog>
</template>
