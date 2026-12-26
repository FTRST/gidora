<script lang="ts">
import { ref } from 'vue'

/** Stays as chosen for the next workflow, until the page is reloaded. */
const shown = ref(false)
</script>

<script setup lang="ts">
import { computed, nextTick, useId, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import { destinations, reachable, type Flow, type Move } from './graph'
import { boxTracks, layout, type Line } from './layout'

// A picture of the list, not a second editor: what someone chooses here opens there.
const props = defineProps<{ flow: Flow }>()
const emit = defineEmits<{ status: [id: string]; move: [move: Move] }>()
const { t, locale } = useI18n()
const display = useNames()
const hint = useId()
const boxes = useTemplateRef<HTMLElement[]>('boxes')
const chosen = ref('')
const isolated = (name?: string) => `\u2068${name}\u2069`
const nameOf = (id: string) => display('status', props.flow.statuses.find((s) => s.id === id)?.name)
const category = { TODO: 'name.toDo', IN_PROGRESS: 'name.inProgress', DONE: 'name.done' }

const picture = computed(() => layout(props.flow))
const start = computed(() => props.flow.moves.find((m) => m.type === 'INITIAL')!.toStatusReference)
const selected = computed(() => props.flow.statuses.find((s) => s.id === chosen.value)?.id ?? start.value)
/** In the order of the picture, which is also the order of the arrow keys. */
const items = computed(() => {
  const reached = reachable(props.flow)
  return picture.value.boxes.map((box) => {
    const status = props.flow.statuses.find((s) => s.id === box.id)!
    const names = destinations(props.flow, box.id).map((s) => isolated(display('status', s.name)))
    return {
      ...box, status,
      marks: [
        ...(start.value === box.id ? [t('workflow.start')] : []),
        ...(props.flow.moves.some((m) => m.type === 'GLOBAL' && m.toStatusReference === box.id) ? [t('workflow.any')] : []),
        ...(reached.has(box.id) ? [] : [t('diagram.unreachable')]),
      ],
      leads: names.length ? t('diagram.leads', { list: names.join(' · ') }) : t('diagram.end'),
    }
  }).sort((a, b) => a.y - b.y || a.x - b.x)
})
const ways = computed(() => picture.value.paths.filter((p) => p.from === selected.value).flatMap((p) => p.lines))
const moves = computed(() => props.flow.moves.filter((m) => m.toStatusReference !== selected.value &&
  (m.type === 'GLOBAL' || m.links.some((l) => l.fromStatusReference === selected.value))))

const at = (l: Line) => ({ gridColumn: `${l.x1} / ${Math.max(l.x2, l.x1 + 1)}`, gridRow: `${l.y1} / ${Math.max(l.y2, l.y1 + 1)}` })
/** Lines are borders. They reach a little further, so that corners are closed. */
const thin = (l: Line) => l.y1 === l.y2 ? '-mt-px ms-[-1px] me-[-1px] border-t-2' : '-mt-px mb-[-1px] ms-[-1px] border-s-2'
const thick = (l: Line) => l.y1 === l.y2 ? '-mt-[2px] ms-[-2px] me-[-2px] border-t-4' : '-mt-[2px] mb-[-2px] ms-[-2px] border-s-4'

async function choose(id: string) {
  chosen.value = id
  await nextTick()
  boxes.value?.find((b) => b.dataset.id === id)?.focus()
}
function onKey(event: KeyboardEvent) {
  if (event.ctrlKey || event.metaKey || event.altKey) return
  const now = items.value.findIndex((i) => i.id === selected.value)
  const last = items.value.length - 1
  const forward = locale.value === 'he' ? 'ArrowLeft' : 'ArrowRight'
  const to = event.key === 'ArrowDown' || event.key === forward ? Math.min(now + 1, last)
    : event.key.startsWith('Arrow') ? Math.max(now - 1, 0)
    : event.key === 'Home' ? 0 : event.key === 'End' ? last : undefined
  if (to === undefined) return
  event.preventDefault()
  void choose(items.value[to]!.id)
}
</script>

<template>
  <section class="mb-4">
    <AppButton :aria-expanded="shown" @click="shown = !shown">{{ t('diagram.show') }}</AppButton>
    <template v-if="shown">
      <p :id="hint" class="my-2 text-muted">{{ t('diagram.hint') }}</p>
      <div class="overflow-x-auto border border-hair p-3">
        <div role="listbox" :aria-label="t('diagram.title')" :aria-describedby="hint" class="grid w-max" :style="{ gridTemplateColumns: picture.columns, gridTemplateRows: picture.rows }" @keydown="onKey">
          <div v-for="(line, n) in picture.lines" :key="'line' + n" aria-hidden="true" class="pointer-events-none border-muted" :class="thin(line)" :style="at(line)" />
          <div v-for="(line, n) in ways" :key="'way' + n" aria-hidden="true" class="pointer-events-none border-ink" :class="thick(line)" :style="at(line)" />
          <div v-for="(dot, n) in picture.dots" :key="'dot' + n" aria-hidden="true" class="pointer-events-none -mt-1 ms-[-4px] size-0 rounded-full border-4 border-ink" :style="{ gridColumn: dot.x, gridRow: dot.y }" />
          <svg v-for="(arrow, n) in picture.arrows" :key="'arrow' + n" aria-hidden="true" viewBox="0 0 14 10" class="pointer-events-none mt-auto ms-[-7px] h-2.5 w-3.5 text-ink" :style="{ gridColumn: arrow.x, gridRow: arrow.y - 1 }"><path d="M0 0h14L7 10z" fill="currentColor" /></svg>
          <div
            v-for="item in items" :key="item.id" ref="boxes" role="option" :data-id="item.id" :aria-selected="item.id === selected" :tabindex="item.id === selected ? 0 : -1"
            class="relative min-h-11 cursor-pointer rounded wrap-anywhere" :class="item.id === selected ? 'border-4 border-selected-rule bg-selected p-1.5 text-selected-ink' : 'border-2 border-rule bg-bg p-2'"
            :style="{ gridColumn: `${item.x} / span ${boxTracks}`, gridRow: item.y }" @click="choose(item.id)"
          >
            <span class="block font-bold"><bdi>{{ display('status', item.status.name) }}</bdi></span>
            <span class="block">{{ t(category[item.status.statusCategory]) }}</span>
            <span v-for="mark in item.marks" :key="mark" class="block text-sm font-bold">{{ mark }}</span>
            <span class="sr-only">{{ item.leads }}</span>
          </div>
        </div>
      </div>
      <p class="mt-3 mb-2 font-bold wrap-anywhere">{{ t('diagram.chosen', { status: isolated(nameOf(selected)) }) }}</p>
      <div class="flex flex-wrap gap-2 wrap-anywhere">
        <AppButton @click="emit('status', selected)">{{ t('diagram.toList') }}</AppButton>
        <AppButton v-for="move in moves" :key="move.id" class="min-w-0 max-w-full" @click="emit('move', move)">
          <span class="min-w-0">{{ t('diagram.move', { move: isolated(move.name), status: isolated(nameOf(move.toStatusReference)) }) }}</span>
        </AppButton>
      </div>
    </template>
  </section>
</template>
