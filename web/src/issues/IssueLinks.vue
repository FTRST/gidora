<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import FormField from '../ui/FormField.vue'
import IconButton from '../ui/IconButton.vue'
import SelectInput from '../ui/SelectInput.vue'
import IssuePicker from './IssuePicker.vue'
import { linkText, otherEnd } from './links'
import { useNames } from './names'
import StatusTag from './StatusTag.vue'
import TypeName from './TypeName.vue'

type Link = Schemas['IssueLinkEnd']
const props = defineProps<{ issue: string; links: Link[]; canLink: boolean; /** Loads the issue again. */ refresh: () => Promise<unknown> }>()
const { t } = useI18n()
const name = useNames()
const root = useTemplateRef<HTMLElement>('root')

/** The links under what they say about this issue, such as "blocks". */
const groups = computed(() => {
  const all = new Map<string, { text: string; links: Link[] }>()
  for (const link of props.links) {
    const text = linkText(link)
    const key = `${link.type.id} ${text.toLowerCase()}`
    if (!all.has(key)) all.set(key, { text, links: [] })
    all.get(key)!.links.push(link)
  }
  return all
})

const open = ref(false)
const kinds = ref<Schemas['IssueLinkType'][]>([])
const kindsFailed = ref(false)
/** The ID of a kind and the side of this issue. */
const relation = ref('')
const other = ref('')
const query = ref('')
const errors = ref<{ relation?: string; issue?: string }>({})
const error = ref('')
const relations = computed(() => {
  const all = kinds.value.flatMap((k) => [
    { value: `${k.id} outward`, text: k.outward!, kind: k.name },
    // The same from both sides: one choice is enough.
    ...(k.inward!.toLowerCase() === k.outward!.toLowerCase() ? [] : [{ value: `${k.id} inward`, text: k.inward!, kind: k.name }]),
  ])
  const shared = (text: string) => all.filter((r) => r.text === text).length > 1
  return [
    { value: '', label: t(kindsFailed.value ? 'issue.loadChoicesFailed' : 'links.chooseRelation') },
    ...all.map(({ value, text, kind }) => ({ value, label: name('link', text) + (shared(text) ? ` (${name('linkType', kind)})` : '') })),
  ]
})
let busy = false

async function start() {
  if (busy) return
  relation.value = other.value = query.value = error.value = ''
  errors.value = {}
  open.value = true
  kindsFailed.value = false
  try {
    const { data } = await api.GET('/rest/api/3/issueLinkType')
    kinds.value = data?.issueLinkTypes ?? []
    kindsFailed.value = !data
  } catch {
    kindsFailed.value = true
  }
}

async function add() {
  if (busy) return
  error.value = ''
  errors.value = {
    ...(!relation.value && { relation: t('links.chooseRelation') }), ...(!other.value && { issue: t('links.choose') }),
  }
  if (Object.keys(errors.value).length) return focusError('#link-form')
  const [id, side] = relation.value.split(' ')
  const [mine, theirs] = [{ key: props.issue }, { key: other.value }]
  busy = true
  try {
    const { response } = await api.POST('/rest/api/3/issueLink', {
      body: { type: { id }, ...(side === 'outward' ? { inwardIssue: mine, outwardIssue: theirs } : { inwardIssue: theirs, outwardIssue: mine }) },
    })
    if (response.ok) {
      await props.refresh()
      open.value = false
    } else error.value = response.status === 413 ? 'links.tooMany' : response.status === 404 ? 'links.refused' : 'issue.saveFailed'
  } catch {
    error.value = 'issue.saveFailed'
  } finally {
    busy = false
  }
}

const removing = ref(false)
const chosen = ref<Link>()
function startRemoving(link: Link) {
  if (busy) return
  chosen.value = link
  error.value = ''
  removing.value = true
}
async function remove() {
  if (busy || !chosen.value) return
  busy = true
  error.value = ''
  const { id } = chosen.value
  let gone = false
  try {
    const { response } = await api.DELETE('/rest/api/3/issueLink/{linkId}', { params: { path: { linkId: id } } })
    if (response.ok || response.status === 404) {
      // 404 also stands for a lost permission. Then the link is still here.
      await props.refresh()
      await nextTick()
      gone = !props.links.some((l) => l.id === id)
    }
  } catch {
    // Said below.
  }
  busy = false
  if (!gone) {
    error.value = 'issue.saveFailed'
    return
  }
  removing.value = false
  // The dialog closes in its own tick, and the button that had the focus is gone.
  await nextTick()
  await nextTick()
  root.value?.querySelector<HTMLElement>('h2')?.focus()
}
</script>

<template>
  <section v-if="links.length || canLink" ref="root" class="min-w-0" :aria-label="t('links.title')">
    <h2 tabindex="-1" class="flex min-h-11 items-center text-lg">{{ t('links.title') }}</h2>
    <div v-for="[key, group] in groups" :key="key" class="mb-3">
      <h3 class="font-bold tracking-normal wrap-anywhere normal-case"><bdi>{{ name('link', group.text) }}</bdi></h3>
      <ul>
        <li v-for="link in group.links" :key="link.id" class="flex items-center gap-3 border-b border-hair py-2">
          <div class="flex min-w-0 grow flex-wrap items-center gap-x-3 gap-y-1">
            <RouterLink :id="`link-${link.id}`" :to="`/browse/${otherEnd(link).key}`" class="inline-flex min-h-6 min-w-0 items-center text-accent underline wrap-anywhere hover:text-accent-hover">
              <span class="min-w-0"><bdi class="font-bold">{{ otherEnd(link).key }}</bdi> <bdi>{{ otherEnd(link).fields?.summary }}</bdi></span>
            </RouterLink>
            <TypeName class="text-sm text-muted" :type="otherEnd(link).fields?.issuetype" />
            <StatusTag v-if="otherEnd(link).fields?.status" class="text-sm" :status="otherEnd(link).fields!.status!" />
          </div>
          <IconButton v-if="canLink" icon="trash" :label="t('links.remove')" :aria-describedby="`link-${link.id}`" @click="startRemoving(link)" />
        </li>
      </ul>
    </div>
    <AppButton v-if="canLink" @click="start">{{ t('links.add') }}</AppButton>

    <AppDialog v-model:open="open" :title="t('links.add')" :dirty="!!(relation || other || query)">
      <form v-if="open" id="link-form" class="wrap-anywhere" novalidate @submit.prevent="add">
        <FormField :label="t('links.relation') + ' *'" :error="errors.relation"><SelectInput v-model="relation" :options="relations" /></FormField>
        <IssuePicker v-model="other" v-model:query="query" :error="errors.issue" :except="issue" />
        <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
      </form>
      <template #footer="{ close }">
        <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
        <AppButton type="submit" form="link-form" variant="primary">{{ t('action.save') }}</AppButton>
      </template>
    </AppDialog>

    <AppDialog v-model:open="removing" :title="t('links.removeTitle')">
      <p v-if="chosen" class="wrap-anywhere"><bdi>{{ name('link', linkText(chosen)) }}</bdi> <bdi class="font-bold">{{ otherEnd(chosen).key }}</bdi> <bdi>{{ otherEnd(chosen).fields?.summary }}</bdi></p>
      <div role="alert"><p v-if="error" class="mt-3 font-bold text-accent">{{ t(error) }}</p></div>
      <template #footer>
        <AppButton @click="removing = false">{{ t('action.cancel') }}</AppButton>
        <AppButton variant="danger" @click="remove">{{ t('links.remove') }}</AppButton>
      </template>
    </AppDialog>
  </section>
</template>
