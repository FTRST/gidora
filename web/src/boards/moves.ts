import { computed, shallowRef, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useUnsaved } from '../app/unsaved'
import { useNames } from '../issues/names'
import { transition } from '../issues/useIssue'

export type Card = Schemas['SoftwareIssueBean']
export type Column = { id: string; name: string; category?: Schemas['StatusCategory'] }
/** The backlog's only list. It has issues of every To Do status. */
export const everything: Column = { id: '', name: '' }
export type Move = { card: Card; column: Column; index: number; transfer?: boolean }

export function inColumn(cards: Card[], column: Column) {
  return column.id ? cards.filter((card) => card.fields?.status?.id === column.id) : cards
}

// Keep the project order too. A transition alone leaves the rank unchanged.
function place(cards: Card[], move: Move) {
  const { column, index } = move
  if (move.transfer) return { changed: false, saved: cards, ordered: cards.filter((c) => c.id !== move.card.id) }
  const from = cards.findIndex((card) => card.id === move.card.id)
  const card = cards[from]!
  const changed = !!column.id && card.fields?.status?.id !== column.id
  if (!changed && inColumn(cards, column).indexOf(card) === index) return { changed, saved: cards, ordered: cards }
  const status = { id: column.id, name: column.name, statusCategory: column.category }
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

export function useMoves(initial: Card[], boardId: number, backlog: boolean, focus: (move: Move) => void) {
  const { t } = useI18n()
  const name = useNames()
  const saved = shallowRef(initial)
  const queue = shallowRef<Move[]>([])
  const cards = computed(() => queue.value.reduce((all, move) => place(all, move).ordered, saved.value))
  const message = ref('')
  const error = ref('')
  useUnsaved(() => queue.value.length > 0)

  const seen = new Set(initial.map((c) => c.id))
  function append(page: Card[]) {
    const added = page.filter((c) => !seen.has(c.id))
    for (const card of added) seen.add(card.id)
    saved.value = saved.value.concat(added)
    return added[0]
  }

  function submit(move: Move) {
    if (!cards.value.some((c) => c.id === move.card.id)) return
    error.value = message.value = ''
    queue.value = [...queue.value, move]
    focus(move)
    if (queue.value.length === 1) void send()
  }

  async function send() {
    while (queue.value.length) {
      const move = queue.value[0]!
      const count = saved.value.length
      const { changed, saved: transitioned, ordered, rank } = place(saved.value, move)
      const id = move.card.id!
      const key = move.card.key
      let failed = false
      let partial = false
      let code = 0
      try {
        if (move.transfer) {
          const endpoint = backlog ? '/rest/agile/1.0/board/{boardId}/issue' : '/rest/agile/1.0/backlog/{boardId}/issue'
          const { response } = await api.POST(endpoint, { params: { path: { boardId } }, body: { issues: [id] } })
          code = response.status
          if (code !== 204) throw new Error()
        } else if (changed) {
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
        // Show more may have appended rows while this request was in flight.
        saved.value = ordered.concat(saved.value.slice(count))
        const position = inColumn(ordered, move.column).findIndex((c) => c.id === id) + 1
        if (move.transfer) message.value = t(backlog ? 'backlog.sentToBoard' : 'backlog.sentToBacklog', { key })
        else if (backlog) message.value = t('backlog.reordered', { key, position })
        else message.value = t('board.moved', { key, status: name('status', move.column.name), position })
      } catch {
        failed = true
        if (partial) saved.value = transitioned
        const reason = code === 404 ? t('issue.notFoundText') : code === 403 || code === 401 ? t('board.denied')
          : code === 400 && move.transfer && !backlog ? t('backlog.onlyToDo')
          : code === 400 || code === 409 ? t('board.stale') : t('error.text')
        error.value = partial ? t('board.partial', { key, reason }) : t('board.failed', { key, reason })
      }
      queue.value = queue.value.slice(1)
      if (failed && !queue.value.length) focus(move)
    }
  }
  return { cards, append, submit, message, error }
}
