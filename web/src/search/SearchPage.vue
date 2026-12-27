<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { pageTitle } from '../app/title'
import { useUnsaved } from '../app/unsaved'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormActions from '../ui/FormActions.vue'
import FormField from '../ui/FormField.vue'
import FormRow from '../ui/FormRow.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import ColumnChooser from './ColumnChooser.vue'
import { catalogue, lastChoice, read, rememberChoice, resolve, standard } from './columns'
import Filters from './Filters.vue'
import JqlInput from './JqlInput.vue'
import Results from './Results.vue'
import SimpleSearch from './SimpleSearch.vue'
import { controls, query, type Controls } from './query'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const filters = shallowRef<Schemas['Filter'][] | undefined>()
const id = computed(() => String(route.query.filter ?? ''))
const current = computed(() => filters.value?.find((f) => f.id === id.value))
// Their owner can change it, and someone may lose sight of what it names.
const hidden = computed(() => !!current.value && current.value.jql === undefined && route.query.jql == null)
const jql = computed(() => String(route.query.jql ?? current.value?.jql ?? ''))
const order = shallowRef<Schemas['JqlQuery']['orderBy']>()
const tree = shallowRef<Schemas['JqlQuery']>()
const values = shallowRef<Controls>()
const draft = ref('')
const error = ref('')
const failed = ref(false)
const advanced = ref(false)
let pending = ''
const retry = ref(0)
const sortedBy = ref('')
const dirty = computed(() => draft.value !== jql.value)
useUnsaved(() => dirty.value)

const fields = shallowRef<Schemas['FieldDetails'][]>([])
const all = computed(() => catalogue(fields.value, t))
const known = (ids: string[]) => resolve(ids, all.value).map((c) => c.id)
// The address wins over the filter's own columns, then the last choice in this browser.
const inAddress = computed(() => read(route.query.columns))
const saved = shallowRef<string[]>()
const last = shallowRef(lastChoice())
const chosen = computed(() => {
  const ids = inAddress.value ?? saved.value ?? last.value
  return ids && known(ids)
})
const defaults = shallowRef<string[]>([])
const usual = computed(() => known(standard(tree.value ?? {}, defaults.value)))
const columns = computed(() => resolve(chosen.value ?? usual.value, all.value))
const same = (a: string[], b?: string[]) => !!b && a.join() === known(b).join()
const rearranged = computed(() => !!inAddress.value && !same(known(inAddress.value), saved.value))

function choose(ids: string[]) {
  const plain = same(ids, usual.value)
  last.value = plain ? undefined : ids
  rememberChoice(last.value)
  const shown = saved.value ? same(ids, saved.value) : plain
  void router.push({ query: { ...route.query, columns: shown ? undefined : ids.join() } })
}

function changeDefaults(ids: string[]) {
  defaults.value = ids
  choose(ids)
}

// A filter of someone else without a star isn't in the list, so ask for it.
const lookup = ref<'' | 'missing' | 'failed'>('')
const again = ref(0)
watch([id, filters, again], async ([wanted, list], _, cleanup) => {
  lookup.value = ''
  if (!wanted || !list || list.some((f) => f.id === wanted)) return
  const controller = new AbortController()
  cleanup(() => controller.abort())
  const { signal } = controller
  try {
    const { data, response } = await api.GET('/rest/api/3/filter/{id}', { signal, params: { path: { id: Number(wanted) } } })
    if (signal.aborted) return
    if (data) filters.value = [...list, data]
    else if (response.status === 404) lookup.value = 'missing'
    else throw new Error()
  } catch {
    if (!signal.aborted) lookup.value = 'failed'
  }
}, { immediate: true })

const asking = ref(false)
let answer: ((discard: boolean) => void) | undefined
onBeforeRouteUpdate((to) => {
  // Changing only the columns keeps an unfinished query.
  const text = String(to.query.jql ?? current.value?.jql ?? '')
  if (!dirty.value || (to.query.filter === route.query.filter && [draft.value, jql.value].includes(text))) return
  return confirmDiscard()
})
function confirmDiscard() {
  answer?.(false)
  asking.value = true
  return new Promise<boolean>((resolve) => { answer = resolve })
}
function reply(discard: boolean) {
  answer?.(discard)
  answer = undefined
  asking.value = false
}
watch(asking, (open) => { if (!open) reply(false) })

watch(current, (f) => { pageTitle.value = f?.name ?? '' })

function apply(text: string) {
  if (text === jql.value) {
    draft.value = text
    retry.value++
    return
  }
  void router.push({ query: { filter: id.value || undefined, jql: text === current.value?.jql ? undefined : text, columns: route.query.columns } })
}

// The form would go away while a query is checked, and the focus with it.
function submit() {
  advanced.value = true
  apply(draft.value)
}

function sort(text: string, column: string) {
  sortedBy.value = column
  apply(text)
}

function change(next: Controls) {
  values.value = next
  pending = query(next, order.value)
  apply(pending)
}

// A filter's query is only known once the filters are there.
const ready = computed(() => !id.value || (!!current.value && !hidden.value))
watch([jql, retry, id, ready], async ([text, , filter], [, , before], cleanup) => {
  const controller = new AbortController()
  cleanup(() => controller.abort())
  if (pending !== text) values.value = undefined
  pending = ''
  draft.value = text
  failed.value = false
  error.value = ''
  tree.value = undefined
  if (filter !== before) saved.value = undefined
  if (!ready.value) return
  try {
    const { signal } = controller
    const [result, list, own, everyone] = await Promise.all([
      text ? api.POST('/rest/api/3/jql/parse', { signal, params: { query: { validation: 'strict' } }, body: { queries: [text] } }) : undefined,
      api.GET('/rest/api/3/field', { signal }),
      id.value ? api.GET('/rest/api/3/filter/{id}/columns', { signal, params: { path: { id: Number(id.value) } } }) : undefined,
      api.GET('/rest/api/3/settings/columns', { signal }),
    ])
    if (signal.aborted) return
    if (!list.data || !everyone.data || (own && !own.data && own.response.status !== 404)) throw new Error()
    fields.value = list.data
    defaults.value = everyone.data.map((c) => c.value!)
    saved.value = own?.data?.map((c) => c.value!)
    let parsed: Schemas['JqlQuery'] = {}
    if (result) {
      if (result.response.status === 400) {
        error.value = result.error?.errorMessages?.[0] ?? t('issue.refused')
        values.value = undefined
        return
      }
      const structure = result.data?.queries[0]?.structure
      if (!structure) throw new Error()
      parsed = structure
    }
    order.value = parsed.orderBy
    tree.value = parsed
    values.value = controls(parsed)
  } catch {
    if (!controller.signal.aborted) failed.value = true
  }
}, { immediate: true })

async function clear() {
  if (dirty.value && !await confirmDiscard()) return
  draft.value = jql.value
  advanced.value = false
  apply('')
}
</script>

<template>
  <PageHeader :title="t('nav.search')">
    <RouterLink to="/bulk" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('bulk.title') }}</RouterLink>
    <RouterLink to="/filters" class="inline-flex min-h-11 items-center font-bold text-accent underline">{{ t('filter.browse') }}</RouterLink>
  </PageHeader>
  <AppDialog v-model:open="asking" :title="t('dialog.discardQuestion')">
    <p>{{ t('dialog.leaveText') }}</p>
    <template #footer>
      <AppButton @click="reply(false)">{{ t('dialog.keepEditing') }}</AppButton>
      <AppButton variant="danger" @click="reply(true)">{{ t('dialog.discard') }}</AppButton>
    </template>
  </AppDialog>
  <Filters v-model="filters" v-model:saved="saved" :current="current" :columns="chosen" :rearranged="rearranged" :jql="jql" :valid="!!tree && draft === jql" />
  <EmptyState v-if="lookup === 'failed'" :title="t('error.title')" :text="t('error.text')">
    <AppButton @click="again++">{{ t('error.retry') }}</AppButton>
  </EmptyState>
  <EmptyState v-else-if="hidden" :title="t('filter.hidden')" :text="t('filter.hiddenText')" />
  <EmptyState v-else-if="lookup" :title="t('filter.missing')">
    <RouterLink class="inline-flex min-h-11 items-center text-accent underline" to="/search">{{ t('search.clear') }}</RouterLink>
  </EmptyState>
  <LoadingSpinner v-else-if="id && filters && !current" />
  <template v-else-if="!id || current">
    <div class="mb-4 flex flex-wrap gap-2">
      <AppButton v-if="values" :disabled="dirty" @click="advanced = !advanced">{{ t(advanced ? 'search.simple' : 'search.jql') }}</AppButton>
      <AppButton @click="clear">{{ t('search.clear') }}</AppButton>
      <ColumnChooser v-if="fields.length" :all="all" :shown="columns.map((c) => c.id)" :standard="usual" :in-filter="!!current" @choose="choose" @defaults="changeDefaults" />
    </div>
    <SimpleSearch v-if="values && !advanced" :values="values" @change="change" />
    <form v-else-if="advanced || tree || error" @submit.prevent="submit">
      <p v-if="tree && !values" class="mb-3">{{ t('search.complex') }}</p>
      <FormRow>
        <FormField :label="t('search.jql')" :error="draft === jql ? error : ''" class="[overflow-wrap:anywhere]">
          <JqlInput v-model="draft" />
        </FormField>
        <FormActions><AppButton type="submit" variant="primary">{{ t('nav.search') }}</AppButton></FormActions>
      </FormRow>
    </form>
    <EmptyState v-if="failed" :title="t('error.title')" :text="t('error.text')">
      <AppButton @click="retry++">{{ t('error.retry') }}</AppButton>
    </EmptyState>
    <Results v-else-if="tree" :key="jql + '\n' + columns.map((c) => c.id)" :jql="jql" :columns="columns" :tree="tree" :sorted-by="sortedBy" @apply="sort" />
    <LoadingSpinner v-else-if="!error" />
  </template>
</template>
