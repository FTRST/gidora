<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api/client'
import { focusError } from '../app/focus'
import { useUnsaved } from '../app/unsaved'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import SelectInput from '../ui/SelectInput.vue'
import LevelMapping from './LevelMapping.vue'
import { securityPath, savePath, type Security } from './security'
import { useHolders } from './schemes'

const props = defineProps<{ project: string }>()
const session = useSessionStore()
const { t } = useI18n()
const { holderName, loadHolders } = useHolders()
const current = ref<Security>()
const all = ref<Security[]>([])
const selected = ref('')
const mapping = ref<Record<string, string>>({})
const state = ref<'loading' | 'ready' | 'failed'>('loading')
const busy = ref(false)
const submitted = ref(false)
const error = ref('')
const options = computed(() => [{ value: '', label: t('security.none') }, ...all.value.map(s => ({ value: String(s.id), label: s.name! }))])
const target = computed(() => all.value.find(s => String(s.id) === selected.value))
const choices = computed(() => target.value?.levels ?? [])
const dirty = computed(() => selected.value !== String(current.value?.id ?? ''))
const removed = computed(() => dirty.value ? current.value?.levels ?? [] : [])
useUnsaved(() => dirty.value)
watch(selected, () => { mapping.value = {}; submitted.value = false; error.value = '' })

async function load() {
  state.value = 'loading'
  try {
    const result = await api.GET('/rest/api/3/project/{projectKeyOrId}/issuesecuritylevelscheme', { params: { path: { projectKeyOrId: props.project } } })
    if (!result.data && result.response.status !== 404) throw new Error()
    current.value = result.data as Security | undefined
    selected.value = String(current.value?.id ?? '')
    if (session.administrator) {
      const { data } = await api.GET(securityPath)
      if (!data) throw new Error()
      all.value = data.issueSecuritySchemes as Security[]
    } else if (current.value) await loadHolders(current.value.members.map(m => ({ holder: m.holder })))
    state.value = 'ready'
  } catch {
    state.value = 'failed'
  }
}
onMounted(load)

async function save() {
  if (busy.value || !dirty.value) return
  submitted.value = true
  if (removed.value.some(l => !mapping.value[l.id!])) return focusError('#project-security')
  busy.value = true
  error.value = ''
  try {
    const { response } = await api.PUT(savePath, { body: { project: props.project, schemeId: Number(selected.value),
      targetVersion: target.value?.version ?? 0, previous: current.value?.id ?? 0, version: current.value?.version ?? 0, mapping: mapping.value } })
    if (response.ok) await load()
    else error.value = response.status === 409 ? 'schemes.conflict' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="mt-6 min-w-0 max-w-2xl wrap-anywhere">
    <h2 class="mb-2 text-xl font-bold">{{ t('security.title') }}</h2>
    <LoadingSpinner v-if="state === 'loading'" />
    <EmptyState v-else-if="state === 'failed'" :title="t('error.title')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
    <template v-else>
      <p v-if="!current">{{ t('security.none') }}</p>
      <RouterLink v-else-if="session.administrator" class="inline-flex min-h-11 items-center text-accent underline" :to="'/people/security/' + current.id"><bdi>{{ current.name }}</bdi></RouterLink>
      <template v-else>
        <p><bdi>{{ current.name }}</bdi></p>
        <ul>
          <li v-for="level in current.levels" :key="level.id">
            <bdi class="font-bold">{{ level.name }}</bdi>
            <span v-for="member in current.members.filter(m => m.issueSecurityLevelId === level.id)" :key="member.id" class="ms-3"><bdi>{{ holderName({ holder: member.holder }) }}</bdi></span>
          </li>
        </ul>
      </template>
      <form v-if="session.administrator" id="project-security" class="mt-3" @submit.prevent="save">
        <FormField :label="t('security.scheme')"><SelectInput v-model="selected" :options="options" /></FormField>
        <LevelMapping v-model="mapping" :removed="removed" :choices="choices" :submitted="submitted" />
        <p v-if="error" role="alert" class="text-accent">{{ t(error) }}</p>
        <AppButton v-if="dirty" type="submit" variant="primary">{{ t('security.save') }}</AppButton>
      </form>
    </template>
  </section>
</template>
