<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, useId, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useNames, type Kind } from '../issues/names'
import TextInput from '../ui/TextInput.vue'
import { scan, type Place } from './scan'
import { asks, fieldOf, insert, readReference, suggest, valueOption, type Option, type Reference } from './suggestions'

// The field for a query, with suggestions. Nothing is chosen at first, so Enter
// still searches. Without suggestions it's a plain text field.
const model = defineModel<string>({ default: '' })
const { t } = useI18n()
const name = useNames()
const id = useId()
const input = useTemplateRef<InstanceType<typeof TextInput>>('input')
const list = ref<HTMLElement[]>([])
const reference = shallowRef<Reference>()
const place = shallowRef<Place>()
const values = shallowRef<Schemas['AutoCompleteSuggestion'][]>([])
const open = ref(false)
const current = ref(-1)

const kinds: Record<string, Kind> = { status: 'status', statusCategory: 'status', issuetype: 'type', priority: 'priority', resolution: 'resolution' }
const options = computed<Option[]>(() => {
  const at = place.value, data = reference.value
  if (!open.value || !at || !data) return []
  const kind = kinds[fieldOf(data, at.field)?.types[0] ?? '']
  const all = [...suggest(at, data), ...values.value.map((v) => {
    const option = valueOption(at, data, v.value!, v.displayName)
    const translated = kind && name(kind, v.value)
    return translated && translated !== v.value ? { ...option, detail: translated } : option
  })]
  // The only match is already there.
  const written = model.value.slice(at.from, at.to)
  return all.length === 1 && all[0]!.insert.trim().toLowerCase() === written.toLowerCase() ? [] : all
})
const shown = computed(() => options.value.length > 0)
watch(options, (all) => { if (current.value >= all.length) current.value = -1 })
watch(current, () => list.value[current.value]?.scrollIntoView({ block: 'nearest' }), { flush: 'post' })

let loading = false
async function load() {
  if (loading || reference.value) return
  loading = true
  try {
    const { data } = await api.GET('/rest/api/3/jql/autocompletedata')
    if (data) reference.value = readReference(data)
  } catch {
    // Searching works without suggestions. The next key tries again.
  }
  loading = false
}

const element = () => input.value!.$el as HTMLInputElement
/** Looks where the caret is. */
function read() {
  const { value, selectionStart, selectionEnd } = element()
  current.value = -1
  place.value = selectionStart === null || selectionStart !== selectionEnd ? undefined : scan(value, selectionStart)
  open.value = !!place.value
  void load()
}
function close() {
  open.value = false
  current.value = -1
}

async function find({ kind, field, typed }: Place, signal: AbortSignal): Promise<Schemas['AutoCompleteSuggestion'][]> {
  if (kind === 'group') {
    const { data } = await api.GET('/rest/api/3/groups/picker', { signal, params: { query: { query: typed, maxResults: 15 } } })
    return (data?.groups ?? []).map((g) => ({ value: g.name }))
  }
  const { data } = await api.GET('/rest/api/3/jql/autocompletedata/suggestions', { signal, params: { query: { fieldName: kind === 'project' ? 'project' : field, fieldValue: typed } } })
  return data?.results ?? []
}

let request: AbortController | undefined
let timer: ReturnType<typeof setTimeout> | undefined
let asked = ''
function stop() {
  clearTimeout(timer)
  request?.abort()
}
watch([place, reference, open], () => {
  stop()
  const at = place.value
  if (!open.value || !at || !reference.value || !asks(at, reference.value)) {
    values.value = []
    return
  }
  // While more is typed, the matches so far stay. Those for another field don't.
  const where = at.kind + at.field.toLowerCase()
  const typed = at.typed.toLowerCase()
  values.value = where === asked ? values.value.filter((v) => v.value!.toLowerCase().includes(typed)) : []
  asked = where
  const mine = (request = new AbortController())
  timer = setTimeout(async () => {
    let found: typeof values.value = []
    try {
      found = await find(at, mine.signal)
    } catch {
      // As above.
    }
    if (!mine.signal.aborted) values.value = found
  }, 150)
})
onBeforeUnmount(stop)

async function choose(option: Option) {
  const result = insert(model.value, place.value!, option)
  model.value = result.query
  close()
  await nextTick()
  const el = element()
  el.focus()
  el.setSelectionRange(result.caret, result.caret)
  if (result.caret === result.query.length) el.scrollLeft = el.scrollWidth
  // Go on with what comes next, but not with the word that was just completed.
  if (/[ (]$/.test(option.insert)) read()
}

function onInput(event: Event) {
  if ((event as InputEvent).isComposing) close()
  else read()
}
function onKey(event: KeyboardEvent) {
  // These keys belong to the input method. Safari only says so with 229.
  if (event.isComposing || event.keyCode === 229) return
  const { key } = event
  if (key === 'ArrowDown' || key === 'ArrowUp') {
    const all = options.value.length
    if (all) {
      event.preventDefault()
      const step = key === 'ArrowDown' ? 1 : -1
      current.value = current.value < 0 && step < 0 ? all - 1 : (current.value + step + all) % all
    } else if (key === 'ArrowDown') {
      event.preventDefault()
      read()
    }
  } else if ((key === 'Enter' || (key === 'Tab' && !event.shiftKey)) && options.value[current.value]) {
    event.preventDefault()
    void choose(options.value[current.value]!)
  } else if (key === 'Escape' && shown.value) {
    event.preventDefault()
    event.stopPropagation()
    close()
  } else if (['Enter', 'ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(key)) close()
}
</script>

<template>
  <div class="relative">
    <TextInput
      ref="input"
      v-model="model"
      dir="ltr"
      role="combobox"
      aria-autocomplete="list"
      :aria-expanded="shown"
      :aria-controls="shown ? id : undefined"
      :aria-activedescendant="shown && current >= 0 ? `${id}-${current}` : undefined"
      autocomplete="off"
      autocapitalize="off"
      autocorrect="off"
      spellcheck="false"
      @input="onInput"
      @keydown="onKey"
      @click="close"
      @blur="close"
    />
    <!-- JQL runs left to right in every language. -->
    <ul
      v-if="shown"
      :id="id"
      dir="ltr"
      role="listbox"
      :aria-label="t('search.suggestions')"
      class="absolute inset-x-0 top-full z-10 mt-1 max-h-60 overflow-y-auto rounded border border-rule bg-bg p-1 text-ink shadow-lg"
      @mousedown.prevent
    >
      <li
        v-for="(option, i) in options"
        :id="`${id}-${i}`"
        :key="i"
        ref="list"
        role="option"
        :aria-selected="i === current"
        class="flex min-h-11 cursor-pointer flex-wrap items-center gap-x-4 rounded px-3 hover:bg-tag aria-selected:bg-selected aria-selected:text-selected-ink aria-selected:underline"
        @click="choose(option)"
      >
        <bdi class="min-w-0 wrap-anywhere"><component :is="part.bold ? 'b' : 'span'" v-for="(part, n) in option.label" :key="n">{{ part.text }}</component></bdi>
        <bdi v-if="option.detail" class="min-w-0 text-sm text-muted wrap-anywhere">{{ option.detail }}</bdi>
      </li>
    </ul>
    <p role="status" class="sr-only">{{ shown ? t('search.suggested', { count: options.length }) : '' }}</p>
  </div>
</template>
