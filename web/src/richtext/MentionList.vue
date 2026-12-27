<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { findGroups, findPeople, type Group, type Person, type Place } from './people'

// People and groups to choose from while someone types a name after @. The
// editor keeps the focus and passes on its keys.
const props = defineProps<{ place: Place; query: string; left: number; top: number }>()
const emit = defineEmits<{ choose: [chosen: Person] }>()
const { t } = useI18n()
const id = useId()
type Choice = Person | Group
/** People first, then groups. */
const choices = ref<Choice[]>()
const current = ref(0)
const list = ref<HTMLElement[]>([])
const isGroup = (choice: Choice): choice is Group => 'tooLarge' in choice
/** A group that is too large stays in the list, where it says why it can't be chosen. */
const refused = (choice: Choice) => isGroup(choice) && choice.tooLarge
// Without a result, a query with a space is most likely just text.
const shown = computed(() => !!choices.value && (choices.value.length > 0 || !props.query.includes(' ')))
const active = computed(() => (shown.value && choices.value?.length ? `${id}-${current.value}` : undefined))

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
      const typed = props.query.trim()
      const found: Choice[] = (await Promise.all([findPeople(props.place, typed, mine.signal), findGroups(props.place, typed, mine.signal)])).flat()
      if (mine.signal.aborted) return
      choices.value = found
      // Enter takes the first one that can be chosen.
      current.value = Math.max(0, found.findIndex((choice) => !refused(choice)))
    } catch {
      if (!mine.signal.aborted) choices.value = undefined
    }
  }, 150)
}, { immediate: true })
onBeforeUnmount(stop)

function choose(choice: Choice) {
  if (!refused(choice)) emit('choose', choice)
}
/** Uses a key, and says whether it did. */
function press(key: string) {
  const all = choices.value ?? []
  if (!shown.value || !all.length) return false
  if (key === 'Enter' || key === 'Tab') choose(all[current.value]!)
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
          v-for="(choice, i) in choices"
          :id="`${id}-${i}`"
          :key="choice.id"
          ref="list"
          role="option"
          :aria-selected="i === current"
          :aria-disabled="refused(choice) || undefined"
          class="flex min-h-11 flex-wrap items-center gap-x-4 rounded px-3 hover:bg-tag aria-selected:bg-selected aria-selected:text-selected-ink"
          :class="refused(choice) ? 'cursor-not-allowed' : 'cursor-pointer'"
          @click="choose(choice)"
        >
          <bdi class="min-w-0 wrap-anywhere" :class="{ 'text-muted': refused(choice) }">{{ choice.name }}</bdi>
          <span v-if="isGroup(choice)" class="min-w-0 text-sm text-muted wrap-anywhere">{{ choice.tooLarge ? t('mention.tooLarge') : t('mention.group') }}</span>
        </li>
      </ul>
      <p v-if="choices && !choices.length" class="p-3 text-sm text-muted">{{ t('mention.nobody') }}</p>
    </div>
    <p role="status" class="sr-only">{{ shown ? (choices?.length ? t('mention.found', { count: choices.length }) : t('mention.nobody')) : '' }}</p>
  </div>
</template>
