import type { Schemas } from '../api/client'

export type Gadget = Schemas['DashboardGadget']
export type Place = Schemas['DashboardGadgetPosition']
export type Move = 'up' | 'down' | 'before' | 'after'

export const inOrder = (gadgets: Gadget[]) => [...gadgets].sort((a, b) => a.position.column - b.position.column || a.position.row - b.position.row)

/** The gadgets of each column, up to the last one that has any. */
export function columns(gadgets: Gadget[]) {
  const last = Math.max(0, ...gadgets.map((g) => g.position.column))
  return Array.from({ length: last + 1 }, (_, column) => inOrder(gadgets).filter((g) => g.position.column === column))
}

/** Where a gadget can go. A row counts the other gadgets above, as in the API. `stacked`
 * is for a narrow window with the columns below each other: up and down
 * then go on into the next column. */
export function moves(gadgets: Gadget[], id: number, stacked: boolean) {
  const all = inOrder(gadgets)
  const at = all.findIndex((g) => g.id === id)
  const out: Partial<Record<Move, Place>> = {}
  if (at < 0) return out
  const { column, row } = all[at]!.position
  const above = all[at - 1]?.position
  const below = all[at + 1]?.position
  if (above && (stacked || above.column === column)) out.up = { ...above }
  if (below?.column === column) out.down = { ...below }
  else if (below && stacked) out.down = { column: below.column, row: below.row + 1 }
  if (stacked) return out
  for (const [move, to] of [['before', column - 1], ['after', column + 1]] as const) {
    if (to >= 0 && to <= 2) out[move] = { column: to, row: Math.min(row, all.filter((g) => g.position.column === to).length) }
  }
  return out
}
