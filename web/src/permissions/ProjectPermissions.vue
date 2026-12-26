<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import AccessReasons from './AccessReasons.vue'
import SchemeGrants from './SchemeGrants.vue'
import { useHolders, type Scheme } from './schemes'

// For people who can manage the project. Only server administrators choose the scheme.
const props = defineProps<{ project: string }>()
const emit = defineEmits<{ changed: [] }>()
const path = '/rest/api/3/project/{projectKeyOrId}/permissionscheme'
const { t } = useI18n()
const session = useSessionStore()
const { roles, loadHolders, holderName } = useHolders()
const scheme = ref<Scheme>()
const failed = ref(false)
const open = ref(false)
const busy = ref(false)
const error = ref('')
const all = ref<Scheme[]>([])
const selected = ref('')
const params = () => ({ path: { projectKeyOrId: props.project }, query: { expand: 'permissions' } })

async function load() {
  failed.value = false
  try {
    const { data } = await api.GET(path, { params: params() })
    if (data) await loadHolders(data.permissions ?? [])
    scheme.value = data as Scheme | undefined
    failed.value = !data
  } catch {
    failed.value = true
  }
}
onMounted(load)

async function start() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const { data } = await api.GET('/rest/api/3/permissionscheme')
    if (data) {
      all.value = data.permissionSchemes as Scheme[]
      selected.value = String(scheme.value?.id)
      open.value = true
    } else failed.value = true
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}

async function save() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const { data, response } = await api.PUT(path, { params: params(), body: { id: Number(selected.value) } })
    if (data) {
      open.value = false
      scheme.value = data as Scheme
      emit('changed')
      await loadHolders(data.permissions ?? []).catch(() => {})
    } else error.value = response.status === 404 ? 'schemes.missing' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="min-w-0 wrap-anywhere">
    <h2 class="text-lg">{{ t('schemes.one') }}</h2>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <LoadingSpinner v-else-if="!scheme" />
    <template v-else>
      <p class="mb-2">
        <RouterLink v-if="session.administrator" class="inline-flex min-h-11 items-center font-bold text-accent underline" :to="`/people/permissions/${scheme.id}`"><bdi>{{ scheme.name }}</bdi></RouterLink>
        <bdi v-else>{{ scheme.name }}</bdi>
      </p>
      <AppButton v-if="session.administrator" @click="start">{{ t('schemes.change') }}</AppButton>
      <details class="mt-2">
        <summary class="min-h-11 cursor-pointer py-2.5 font-bold">{{ t('schemes.who') }}</summary>
        <SchemeGrants heading="h3" :grants="scheme.permissions ?? []" :holder-name="holderName" />
      </details>
      <!-- A change of the scheme makes the old answer wrong. -->
      <AccessReasons :key="scheme.id" :project="project" :roles="roles" />
    </template>
    <AppDialog v-model:open="open" :title="t('schemes.change')" :dirty="selected !== String(scheme?.id)">
      <form id="project-scheme" @submit.prevent="save">
        <FormField :label="t('schemes.one')"><SelectInput v-model="selected" dir="auto" :disabled="busy" :options="all.map((s) => ({ value: String(s.id), label: s.name }))" /></FormField>
        <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="project-scheme" variant="primary">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
