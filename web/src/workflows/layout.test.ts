import { expect, it } from 'vitest'
import type { Flow, Move } from './graph'
import { boxTracks, layout, type Line } from './layout'

/** `moves` are pairs such as 'a b'. A target alone can be reached from any status. */
function flow(ids: string[], moves: string[], start = ids[0]!): Flow {
  return {
    id: 'flow', name: 'Flow', version: {}, statuses: ids.map((id) => ({ id, name: id, statusCategory: 'TODO' })),
    moves: [{ id: '0', name: 'Create', type: 'INITIAL', toStatusReference: start, links: [] }, ...moves.map((m, n): Move => {
      const [from, to] = m.split(' ')
      return { id: String(n + 1), name: m, type: to ? 'DIRECTED' : 'GLOBAL', toStatusReference: to ?? from!, links: to ? [{ fromStatusReference: from! }] : [] }
    })],
  }
}
/** The boxes from top to bottom, one text for each row. */
function rows(f: Flow) {
  const all = new Map<number, { x: number; id: string }[]>()
  for (const b of layout(f).boxes) all.set(b.y, [...(all.get(b.y) ?? []), b])
  return [...all].sort(([a], [b]) => a - b).map(([, row]) => row.sort((a, b) => a.x - b.x).map((b) => b.id).join(' '))
}
const across = (l: Line) => l.y1 === l.y2

/** What must be true of every picture. */
function check(f: Flow) {
  const { boxes, paths, lines } = layout(f)
  expect(boxes.map((b) => b.id)).toEqual(f.statuses.map((s) => s.id))
  expect(new Set(boxes.map((b) => `${b.x} ${b.y}`)).size).toBe(boxes.length)
  for (const b of boxes) {
    expect((b.x - 1) % (boxTracks + 1)).toBe(0)
    // A line would have to be inside the box, not only at its edge.
    expect(lines.filter((l) => l.x1 < b.x + boxTracks && l.x2 > b.x && l.y1 < b.y + 1 && l.y2 > b.y)).toEqual([])
  }
  const expected = new Set(f.moves.filter((m) => m.type === 'DIRECTED').flatMap((m) =>
    m.links.filter((l) => l.fromStatusReference !== m.toStatusReference).map((l) => `${l.fromStatusReference} ${m.toStatusReference}`)))
  expect(paths.map((p) => `${p.from} ${p.to}`).sort()).toEqual([...expected].sort())
  const pieces = new Map<string, { from: string; to: string }>()
  for (const p of paths) {
    const from = boxes.find((b) => b.id === p.from)!
    const to = boxes.find((b) => b.id === p.to)!
    // From the bottom of one box to the top of the other, each line starting where the last one ended.
    let at = { x: p.lines[0]!.x1, y: from.y + 1 }
    expect(at.x > from.x && at.x < from.x + boxTracks).toBe(true)
    for (const l of p.lines) {
      const ends = [{ x: l.x1, y: l.y1 }, { x: l.x2, y: l.y2 }]
      const start = ends.findIndex((e) => e.x === at.x && e.y === at.y)
      expect(start, `${p.from} ${p.to}`).toBeGreaterThanOrEqual(0)
      at = ends[1 - start]!
      // Lines only lie on each other if they go to the same status or leave the same one.
      const steps = across(l) ? l.x2 - l.x1 : l.y2 - l.y1
      for (let n = 0; n < steps; n++) {
        const piece = across(l) ? `across ${l.x1 + n} ${l.y1}` : `down ${l.x1} ${l.y1 + n}`
        const other = pieces.get(piece) ?? p
        if (other.from !== p.from && other.to !== p.to) throw new Error(`${p.from} ${p.to} lies on ${other.from} ${other.to}`)
        pieces.set(piece, p)
      }
    }
    expect(at.y).toBe(to.y)
    expect(at.x > to.x && at.x < to.x + boxTracks).toBe(true)
  }
}

it('puts a chain in one column, whatever leads back or skips a step', () => {
  const f = flow(['a', 'b', 'c', 'd'], ['a b', 'b c', 'c d', 'a d', 'd a', 'c b'])
  expect(rows(f)).toEqual(['a', 'b', 'c', 'd'])
  check(f)
})

it('starts with the starting status, not with the first one', () => {
  expect(rows(flow(['done', 'doing', 'todo'], ['todo doing', 'doing done'], 'todo'))).toEqual(['todo', 'doing', 'done'])
})

it('puts branches side by side in the order of the workflow, three in a row', () => {
  const f = flow(['a', 'b', 'c', 'd', 'e', 'f'], ['a f', 'a e', 'a d', 'a c', 'a b', 'b f'])
  expect(rows(f)).toEqual(['a', 'b c d', 'e', 'f'])
  check(f)
})

it('draws no line for moves from any status or to the same one', () => {
  const f = flow(['a', 'b', 'c'], ['a', 'b', 'c', 'b b'])
  expect(rows(f)).toEqual(['a', 'b c'])
  expect(layout(f)).toMatchObject({ lines: [], paths: [], arrows: [] })
  check(f)
})

it('puts what can’t be reached at the bottom, also a loop', () => {
  const f = flow(['x', 'a', 'y', 'b', 'any'], ['a b', 'x y', 'y x', 'any'], 'a')
  expect(rows(f)).toEqual(['a', 'b any', 'x', 'y'])
  check(f)
})

it('joins lines to one status under one arrow, and marks where they join', () => {
  const f = flow(['a', 'b', 'c', 'd'], ['a b', 'a c', 'b d', 'c d', 'd a', 'b a'])
  expect(layout(f).arrows).toHaveLength(4)
  expect(layout(f).dots.length).toBeGreaterThan(0)
  check(f)
})

it('draws one status alone', () => {
  check(flow(['a'], []))
  expect(layout(flow(['a'], [])).rows.split(' ')).toEqual(['0.25rem', 'auto', '0.25rem'])
})

it('gives the same picture for the same workflow, up to 50 statuses in any tangle', () => {
  const ids = Array.from({ length: 50 }, (_, n) => 's' + n)
  let seed = 7
  const random = (n: number) => (seed = (seed * 48271) % 2147483647) % n
  for (const size of [2, 5, 12, 50]) {
    for (let round = 0; round < 5; round++) {
      const used = ids.slice(0, size)
      const f = flow(used, Array.from({ length: size * 2 }, () => random(6) ? `${used[random(size)]} ${used[random(size)]}` : used[random(size)]!), used[random(size)])
      check(f)
      expect(layout(structuredClone(f))).toEqual(layout(f))
    }
  }
  check(flow(ids.slice(0, 12), ids.slice(0, 12).flatMap((a) => ids.slice(0, 12).map((b) => `${a} ${b}`))))
})
