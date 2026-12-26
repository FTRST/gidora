import { computed, shallowRef, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useUnsaved } from '../app/unsaved'
import { useNames } from '../issues/names'
import { transition } from '../issues/useIssue'

export type Card = Schemas['SoftwareIssueBean']
export type Column = { name: string; id: string }
export type Move = { card: Card; column: Column; index: number }

export function inColumn(cards: Card[], column: Column) {
  return cards.filter((card) => card.fields?.status?.id === column.id)
}

// Keep the project order too. A transition alone leaves the rank unchanged.
function place(cards: Card[], move: Move) {
  const { column, index } = move
  const from = cards.findIndex((card) => card.id === move.card.id)
  const card = cards[from]!
  const changed = card.fields?.status?.id !== column.id
  if (!changed && inColumn(cards, column).indexOf(card) === index) return { changed, saved: cards, ordered: cards }
  const status = { id: column.id, name: column.name }
  const saved = cards.slice()
  if (changed) saved[from] = { ...card, fields: { ...card.fields, status } }
  const ordered = saved.slice()
  const [moving] = ordered.splice(from, 1)
  const others = inColumn(ordered, column)
  const before = others[index]
  const anchor = before ?? others.at(-1)
  if (!anchor) return { changed, saved, ordered: saved }
  const at = ordered.indexOf(anchor) + (before ? 0 : 1)
  ordered.splice(at, 0, moving!)
  const rank = before ? { rankBeforeIssue: anchor.id } : { rankAfterIssue: anchor.id }
  return { changed, saved, ordered, rank }
}

export function useMoves(initial: Card[], focus: (move: Move) => void) {
  const { t } = useI18n()
  const name = useNames()
  const saved = shallowRef(initial)
  const queue = shallowRef<Move[]>([])
  const cards = computed(() => queue.value.reduce((all, move) => place(all, move).ordered, saved.value))
  const message = ref('')
  const error = ref('')
  useUnsaved(() => queue.value.length > 0)

  function submit(move: Move) {
    error.value = message.value = ''
    queue.value = [...queue.value, move]
    focus(move)
    if (queue.value.length === 1) void send()
  }

  async function send() {
    while (queue.value.length) {
      const move = queue.value[0]!
      const { changed, saved: transitioned, ordered, rank } = place(saved.value, move)
      const id = move.card.id!
      const key = move.card.key
      let failed = false
      let partial = false
      let code = 0
      try {
        if (changed) {
          code = await transition(id, move.column.id)
          if (code !== 204) throw new Error()
          partial = true
          code = 0
        }
        if (rank) {
          const { response } = await api.PUT('/rest/agile/1.0/issue/rank', { body: { issues: [id], ...rank } })
          code = response.status
          if (code !== 204) throw new Error()
        }
        saved.value = ordered
        const position = inColumn(ordered, move.column).findIndex((c) => c.id === id) + 1
        message.value = t('board.moved', { key, status: name(move.column.name), position })
      } catch {
        failed = true
        if (partial) saved.value = transitioned
        const reason = code === 404 ? t('issue.notFoundText') : code === 403 || code === 401 ? t('board.denied')
          : code === 400 || code === 409 ? t('board.stale') : t('error.text')
        error.value = partial ? t('board.partial', { key, reason }) : t('board.failed', { key, reason })
      }
      queue.value = queue.value.slice(1)
      if (failed && !queue.value.length) focus(move)
    }
  }
  return { cards, submit, message, error }
}
