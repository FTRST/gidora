<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { failure } from '../fields/fields'
import TypesInTheWay from '../fields/TypesInTheWay.vue'
import TypeName from '../issues/TypeName.vue'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'

// Which types the project offers. Only server administrators choose the scheme.
const props = defineProps<{ project: string; types: readonly Schemas['IssueTypeDetails'][]; fixed?: boolean }>()
const emit = defineEmits<{ changed: [types: Schemas['IssueTypeDetails'][]] }>()
const { t } = useI18n()
const session = useSessionStore()
const data = ref<Schemas['IssueTypeCatalogue']>()
const open = ref(false)
const selected = ref('')
const error = ref('')
const inTheWay = ref({ count: 0, jql: '' })
const current = computed(() => data.value?.schemes.find((s) => s.projects.some((p) => p.id === props.project)))
const next = computed(() => data.value?.schemes.find((s) => s.id === selected.value))
const offered = computed(() => next.value?.issueTypeIds.map((id) => data.value!.types.find((x) => x.id === id)!) ?? [])
let busy = false

const clear = () => {
  error.value = ''
  inTheWay.value = { count: 0, jql: '' }
}
async function start() {
  if (busy) return
  busy = true
  clear()
  try {
    const { data: found, response } = await api.GET('/rest/gidora/1/issue-types')
    data.value = found
    if (!current.value) {
      error.value = failure(response.ok ? 404 : response.status)
      return
    }
    selected.value = current.value.id
    open.value = true
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}

async function save() {
  if (busy || !next.value) return
  busy = true
  clear()
  const scheme = next.value
  try {
    const { response, error: problem } = await api.PUT('/rest/api/3/issuetypescheme/project', { body: { projectId: props.project, issueTypeSchemeId: scheme.id } })
    if (response.ok) {
      emit('changed', offered.value.map(({ id, name, description, avatarId, hierarchyLevel }) => ({ id, name, description, avatarId, hierarchyLevel, subtask: hierarchyLevel < 0 })))
      open.value = false
      return
    }
    const count = Number((problem as Schemas['ErrorCollection'] | undefined)?.errors?.issues ?? 0)
    if (count) inTheWay.value = { count, jql: `project = ${props.project} AND type not in (${scheme.issueTypeIds.join(', ')})` }
    else error.value = failure(response.status)
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}
</script>

<template>
  <section class="min-w-0 wrap-anywhere">
    <h2 class="text-lg">{{ t('fields.types') }}</h2>
    <ul class="mb-2 flex flex-wrap gap-x-4 gap-y-1">
      <li v-for="type in types" :key="type.id" class="min-w-0"><TypeName :type="type" /></li>
    </ul>
    <AppButton v-if="session.administrator && !fixed" @click="start">{{ t('types.choose') }}</AppButton>
    <p v-if="!open" role="alert" class="text-accent">{{ error && t(error) }}</p>
    <AppDialog v-model:open="open" :title="t('types.choose')" :dirty="selected !== current?.id && !inTheWay.count">
      <form id="project-types" class="wrap-anywhere" @submit.prevent="save">
        <FormField :label="t('types.scheme')"><SelectInput v-model="selected" :options="data?.schemes.map((s) => ({ value: s.id, label: s.name })) ?? []" @update:model-value="clear" /></FormField>
        <ul class="flex flex-wrap gap-x-4 gap-y-1">
          <li v-for="type in offered" :key="type.id" class="min-w-0"><TypeName :type="type" /></li>
        </ul>
        <p role="alert" class="text-accent">{{ error && t(error) }}</p>
        <TypesInTheWay v-bind="inTheWay" />
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="project-types" variant="primary">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
