import { computed, onUnmounted, ref, shallowRef, type Ref } from 'vue'
import { inColumn, type Card, type Column, type Move } from './moves'

export function useDrag(cards: Ref<Card[]>, groups: Ref<Column[]>, lists: Readonly<Ref<HTMLElement | null>>, submit: (move: Move) => void) {
  const press = shallowRef<{ id: number; card: Card; x: number; y: number }>()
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
    if (!event.isPrimary || event.button !== 0) return
    suppressClick = false
    const control = (event.target as Element).closest('a, [data-drag]')
    if (!control || (event.pointerType !== 'mouse' && control.tagName === 'A')) return
    control.setPointerCapture(event.pointerId)
    press.value = { id: event.pointerId, card, x: event.clientX, y: event.clientY }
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

  // Near an edge, bring in the columns that don't fit.
  function sideways(x: number) {
    const el = lists.value
    if (!el || el.scrollWidth <= el.clientWidth) return 0
    const { left, right } = el.getBoundingClientRect()
    return x < left + 40 ? -12 : x > right - 40 ? 12 : 0
  }

  function track(event: PointerEvent) {
    if (!press.value || press.value.id !== event.pointerId) return
    const { card, x, y } = press.value
    const { clientX, clientY } = event
    if (!dragging.value && Math.hypot(x - clientX, y - clientY) < 6) return
    dragging.value = suppressClick = true
    cancelAnimationFrame(frame)
    function update() {
      const next = destination(card, clientX, clientY)
      if (next?.column.id !== drop.value?.column.id || next?.index !== drop.value?.index) drop.value = next
      const step = clientY < 40 ? -12 : clientY > innerHeight - 40 ? 12 : 0
      const side = sideways(clientX)
      if (step || side) {
        window.scrollBy({ top: step, behavior: 'instant' })
        lists.value?.scrollBy({ left: side, behavior: 'instant' })
        if (!reducedMotion.matches) frame = requestAnimationFrame(update)
      }
    }
    update()
  }

  function finish(event: PointerEvent) {
    if (press.value?.id !== event.pointerId) return
    const move = dragging.value && destination(press.value.card, event.clientX, event.clientY)
    cancel()
    if (move) submit(move)
  }

  function cancel() {
    cancelAnimationFrame(frame)
    press.value = undefined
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
  return { press, dragging, drop, before, start, track, finish, cancel, click }
}
