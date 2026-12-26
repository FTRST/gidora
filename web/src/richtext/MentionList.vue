<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { findPeople, type Person, type Place } from './people'

// People to choose from while someone types a name after @. The editor keeps
// the focus and passes on its keys.
const props = defineProps<{ place: Place; query: string; left: number; top: number }>()
const emit = defineEmits<{ choose: [person: Person] }>()
const { t } = useI18n()
const id = useId()
const people = ref<Person[]>()
const current = ref(0)
const list = ref<HTMLElement[]>([])
// Without a result, a query with a space is most likely just text.
const shown = computed(() => !!people.value && (people.value.length > 0 || !props.query.includes(' ')))
const active = computed(() => (shown.value && people.value?.length ? `${id}-${current.value}` : undefined))

let request: AbortController | undefined
let timer: ReturnType<typeof setTimeout> | undefined
function stop() {
  clearTimeout(timer)
  request?.abort()
}
watch(() => [props.query, JSON.stringify(props.place)], () => {
  stop()
  const mine = (request = new AbortController())
  timer = setTimeout(async () => {
    try {
      const found = await findPeople(props.place, props.query.trim(), mine.signal)
      if (mine.signal.aborted) return
      people.value = found
      current.value = 0
    } catch {
      if (!mine.signal.aborted) people.value = undefined
    }
  }, 150)
}, { immediate: true })
onBeforeUnmount(stop)

/** Uses a key, and says whether it did. */
function press(key: string) {
  const all = people.value ?? []
  if (!shown.value || !all.length) return false
  if (key === 'Enter' || key === 'Tab') emit('choose', all[current.value]!)
  else if (key === 'ArrowDown') current.value = (current.value + 1) % all.length
  else if (key === 'ArrowUp') current.value = (current.value + all.length - 1) % all.length
  else return false
  return true
}
watch(current, () => list.value[current.value]?.scrollIntoView({ block: 'nearest' }), { flush: 'post' })
defineExpose({ press, active, id, shown })
</script>

<template>
  <div>
    <div v-show="shown" class="absolute z-10 mt-1 w-72 max-w-full rounded border border-rule bg-bg p-1 text-ink shadow-lg" :style="{ left: `${left}px`, top: `${top}px` }" @mousedown.prevent>
      <ul :id="id" role="listbox" :aria-label="t('mention.people')" class="max-h-60 overflow-y-auto">
        <li
          v-for="(person, i) in people"
          :id="`${id}-${i}`"
          :key="person.id"
          ref="list"
          role="option"
          :aria-selected="i === current"
          class="flex min-h-11 cursor-pointer items-center rounded px-3 hover:bg-tag aria-selected:bg-selected aria-selected:text-selected-ink"
          @click="emit('choose', person)"
        >
          <bdi class="wrap-anywhere">{{ person.name }}</bdi>
        </li>
      </ul>
      <p v-if="people && !people.length" class="p-3 text-sm text-muted">{{ t('mention.nobody') }}</p>
    </div>
    <p role="status" class="sr-only">{{ shown ? (people?.length ? t('mention.found', { count: people.length }) : t('mention.nobody')) : '' }}</p>
  </div>
</template>
