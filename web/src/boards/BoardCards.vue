<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, shallowRef, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useNames } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import FormField from '../ui/FormField.vue'
import SelectInput from '../ui/SelectInput.vue'
import { inColumn, useMoves, type Card, type Column, type Move } from './moves'

const props = defineProps<{ issues: Card[]; columns: Column[]; canMove: boolean }>()
const { t } = useI18n()
const name = useNames()
const board = useTemplateRef<HTMLElement>('board')
const active = ref(props.columns[0]!.id)
const { cards, submit, message, error } = useMoves(props.issues, focus)
const groups = computed(() => props.columns.map((column) => ({ ...column, cards: inColumn(cards.value, column) })))

async function focus({ card }: Move) {
  const group = groups.value.find((g) => g.cards.some((c) => c.id === card.id))
  if (!group) return
  active.value = group.id
  await nextTick()
  board.value?.querySelector<HTMLElement>(`[data-card="${CSS.escape(card.id!)}"] a`)?.focus()
}

const open = ref(false)
const selected = shallowRef<Card>()
const target = ref('')
const position = ref('top')
const same = computed(() => target.value === selected.value?.fields?.status?.id)
const positions = computed(() => [
  { value: 'top', label: t('board.top') },
  ...(same.value ? [{ value: 'up', label: t('board.up') }, { value: 'down', label: t('board.down') }] : []),
  { value: 'bottom', label: t('board.bottom') },
])

function choose(card: Card) {
  selected.value = card
  target.value = card.fields!.status!.id!
  position.value = 'top'
  open.value = true
}

async function apply() {
  const card = selected.value!
  const column = groups.value.find((g) => g.id === target.value)!
  const current = column.cards.findIndex((c) => c.id === card.id)
  const last = column.cards.length - Number(current >= 0)
  const index = position.value === 'top' ? 0 : position.value === 'bottom' ? last
    : Math.max(0, Math.min(last, current + (position.value === 'up' ? -1 : 1)))
  open.value = false
  await nextTick()
  submit({ card, column, index })
}

let press: { id: number; card: Card; x: number; y: number } | undefined
const dragging = ref(false)
const drop = shallowRef<Move>()
const before = computed(() => {
  const move = drop.value
  if (!move) return
  return inColumn(cards.value, move.column).filter((c) => c.id !== move.card.id)[move.index]
})
let suppressClick = false
let frame = 0
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)')

function start(event: PointerEvent, card: Card) {
  if (!props.canMove || !event.isPrimary || event.button !== 0) return
  suppressClick = false
  const control = (event.target as Element).closest('a, button')
  if (!control || (event.pointerType !== 'mouse' && control.tagName === 'A')) return
  control.setPointerCapture(event.pointerId)
  press = { id: event.pointerId, card, x: event.clientX, y: event.clientY }
}

function destination(card: Card, x: number, y: number) {
  const section = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-column]')
  const column = groups.value.find((g) => g.id === section?.dataset.column)
  if (!section || !column) return
  let index = 0
  for (const item of section.querySelectorAll<HTMLElement>('[data-card]')) {
    if (item.dataset.card === card.id) continue
    const rect = item.getBoundingClientRect()
    if (y < rect.top + rect.height / 2) break
    index++
  }
  return { card, column, index }
}

function track(event: PointerEvent) {
  if (!press || press.id !== event.pointerId) return
  const { card, x, y } = press
  const { clientX, clientY } = event
  if (!dragging.value && Math.hypot(x - clientX, y - clientY) < 6) return
  dragging.value = suppressClick = true
  cancelAnimationFrame(frame)
  function update() {
    const next = destination(card, clientX, clientY)
    if (next?.column.id !== drop.value?.column.id || next?.index !== drop.value?.index) drop.value = next
    const step = clientY < 40 ? -12 : clientY > innerHeight - 40 ? 12 : 0
    if (step) {
      window.scrollBy({ top: step, behavior: 'instant' })
      if (!reducedMotion.matches) frame = requestAnimationFrame(update)
    }
  }
  update()
}

function finish(event: PointerEvent) {
  if (press?.id !== event.pointerId) return
  const move = dragging.value && destination(press.card, event.clientX, event.clientY)
  cancel()
  if (move) submit(move)
}

function cancel() {
  cancelAnimationFrame(frame)
  press = undefined
  dragging.value = false
  drop.value = undefined
}
onUnmounted(cancel)

function click(event: MouseEvent) {
  if (suppressClick && event.detail) {
    event.preventDefault()
    event.stopPropagation()
  }
  suppressClick = false
}
</script>

<template>
  <div ref="board" @pointermove="track" @pointerup="finish" @pointercancel="cancel" @lostpointercapture="cancel" @click.capture="click">
    <p role="status" class="sr-only">{{ message }}</p>
    <p role="alert" class="sticky top-0 z-10 bg-bg font-bold text-accent wrap-anywhere">{{ error }}</p>
    <div class="mb-4 flex flex-wrap gap-2 md:hidden">
      <AppButton v-for="column in groups" :key="column.id" :data-column="column.id" :aria-pressed="active === column.id"
        :class="{ 'outline-4 outline-accent': drop?.column.id === column.id }"
        class="grow aria-pressed:border-selected-rule aria-pressed:bg-selected aria-pressed:text-selected-ink aria-pressed:underline"
        @click="active = column.id">{{ name(column.name) }} ({{ column.cards.length }})</AppButton>
    </div>
    <div class="grid gap-4 md:grid-cols-3">
      <section v-for="column in groups" :key="column.id" :data-column="column.id" :class="{ 'max-md:hidden': column.id !== active }" class="min-w-0 pb-6">
        <h2 class="mb-3 flex items-center justify-between gap-2 border-b-4 border-rule py-2">
          {{ name(column.name) }} <span class="rounded bg-tag px-2">{{ column.cards.length }}</span>
        </h2>
        <EmptyState v-if="!column.cards.length" quiet :title="t('board.empty')" />
        <ul v-else class="grid gap-3">
          <li v-for="card in column.cards" :key="card.id" :data-card="card.id"
            class="relative min-w-0 select-none rounded border border-hair hover:border-accent"
            :class="{ 'opacity-50': dragging && press?.card.id === card.id }" @pointerdown="start($event, card)">
            <span v-if="before === card" class="absolute inset-x-0 -top-2 border-t-4 border-accent"></span>
            <RouterLink :to="`/browse/${card.key}`" draggable="false" class="group grid min-h-11 gap-2 p-3 wrap-anywhere">
              <span class="font-bold text-accent group-hover:underline"><bdi>{{ card.key }}</bdi></span>
              <span class="text-lg font-bold leading-tight"><bdi>{{ card.fields?.summary }}</bdi></span>
              <span class="flex flex-wrap gap-2 text-sm">
                <span class="rounded bg-tag px-2"><span class="sr-only">{{ t('issue.type') }} </span>{{ name(card.fields?.issuetype?.name) }}</span>
                <span class="rounded bg-tag px-2"><span class="sr-only">{{ t('issue.priority') }} </span>{{ name(card.fields?.priority?.name) }}</span>
              </span>
              <span class="text-muted"><span class="sr-only">{{ t('issue.assignee') }} </span><bdi>{{ card.fields?.assignee?.displayName ?? t('issue.nobody') }}</bdi></span>
            </RouterLink>
            <AppButton v-if="canMove" class="mx-3 mb-3 touch-none cursor-grab" :aria-label="t('board.moveCard', { key: card.key })" @click="choose(card)">
              {{ t('board.move') }}
            </AppButton>
          </li>
        </ul>
        <div v-if="drop?.column.id === column.id && !before" class="mt-1 -mb-2 border-t-4 border-accent"></div>
      </section>
    </div>
  </div>
  <AppDialog v-model:open="open" :title="t('board.moveCard', { key: selected?.key })" :dirty="!same || position !== 'top'">
    <FormField :label="t('issue.status')">
      <SelectInput v-model="target" :options="columns.map((c) => ({ value: c.id, label: name(c.name) }))" @update:model-value="position = 'top'" />
    </FormField>
    <FormField :label="t('board.position')"><SelectInput v-model="position" :options="positions" /></FormField>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="primary" @click="apply">{{ t('board.move') }}</AppButton>
    </template>
  </AppDialog>
</template>
