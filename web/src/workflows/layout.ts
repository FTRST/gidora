import type { Flow } from './graph'

/** A line between two crossings of grid lines, which count from 1 as in CSS. */
export type Line = { x1: number; y1: number; x2: number; y2: number }
export type Box = { id: string; x: number; y: number }
export type Layout = {
  /** Each covers `boxTracks` columns and one row. */
  boxes: Box[]
  /** Everything there is to draw, without overlaps. */
  lines: Line[]
  /** Where lines join. Those that only cross have none. */
  dots: { x: number; y: number }[]
  /** Points at the top of the boxes that lines lead to. */
  arrows: { x: number; y: number }[]
  /** The way from each status to those that it leads to. */
  paths: { from: string; to: string; lines: Line[] }[]
  columns: string
  rows: string
}

export const boxTracks = 3
const perRow = 3
const stride = boxTracks + 1 // with the gap after a box
// Lines come in at the middle of a box and go out nearer to its start.
const exit = (column: number) => column * stride + 2
const entrance = (column: number) => column * stride + 3

/** Puts the statuses in rows and draws the moves between them. Moves from any status and
 * from a status to itself have no line. The result only depends on the workflow. */
export function layout(f: Flow): Layout {
  const ids = f.statuses.map((s) => s.id)
  const next = new Map(ids.map((id) => [id, new Set<string>()]))
  for (const m of f.moves) {
    if (m.type !== 'DIRECTED' || !next.has(m.toStatusReference)) continue
    for (const { fromStatusReference: from } of m.links) if (from !== m.toStatusReference) next.get(from)?.add(m.toStatusReference)
  }
  const place = places(f, ids, next)
  const depth = 1 + Math.max(...[...place.values()].map((p) => p.row))
  const width = 1 + Math.max(...[...place.values()].map((p) => p.column))

  // Channel n is the space above row n. A line leaves into the channel below its box and
  // arrives from the one above. If those differ, it goes around the boxes in a trunk.
  type Net = { to: string; from: string[]; direct?: string; trunk: number; lanes: Map<number, { from: number; to: number; lane: number }> }
  const nets: Net[] = ids.flatMap((to) => {
    const all = ids.filter((from) => next.get(from)!.has(to))
    const { row, column } = place.get(to)!
    const direct = all.find((from) => place.get(from)!.row + 1 === row && place.get(from)!.column === column)
    return all.length ? [{ to, direct, from: all.filter((id) => id !== direct), trunk: -1, lanes: new Map() }] : []
  })
  const channels = (n: Net) => [place.get(n.to)!.row, ...n.from.map((id) => place.get(id)!.row + 1)]
  const reach = (n: Net) => [Math.min(...channels(n)), Math.max(...channels(n))] as const
  const length = (n: Net) => reach(n)[1] - reach(n)[0]
  const trunks: (readonly [number, number])[][] = []
  // Short trunks go next to the boxes, so that fewer lines cross.
  for (const n of nets.filter((n) => length(n)).sort((a, b) => length(a) - length(b))) {
    const [top, bottom] = reach(n)
    n.trunk = trunks.findIndex((used) => used.every(([a, b]) => b < top || bottom < a))
    if (n.trunk < 0) n.trunk = trunks.push([]) - 1
    trunks[n.trunk]!.push([top, bottom])
  }
  const trunkLine = (n: Net) => width * stride + 1 + n.trunk

  const lanes: { from: number; to: number }[][][] = Array.from({ length: depth + 1 }, () => [])
  for (const n of nets) {
    const arrival = place.get(n.to)!
    const ends = new Map<number, number[]>()
    for (const id of n.from) {
      const { row, column } = place.get(id)!
      ends.set(row + 1, [...(ends.get(row + 1) ?? [n.trunk < 0 ? entrance(arrival.column) : trunkLine(n)]), exit(column)])
    }
    if (n.from.length) ends.set(arrival.row, [...(ends.get(arrival.row) ?? []), entrance(arrival.column), ...(n.trunk < 0 ? [] : [trunkLine(n)])])
    for (const [channel, xs] of ends) {
      const [from, to] = [Math.min(...xs), Math.max(...xs)]
      const used = lanes[channel]!
      let lane = used.findIndex((list) => list.every((l) => l.to < from || to < l.from))
      if (lane < 0) lane = used.push([]) - 1
      used[lane]!.push({ from, to })
      n.lanes.set(channel, { from, to, lane })
    }
  }

  // Each channel has a track above every lane and one below the last, for the arrowheads.
  const top: number[] = []
  let line = 1
  for (const used of lanes) {
    top.push(line)
    line += used.length + 2
  }
  const boxLine = (row: number) => top[row + 1]! - 1
  const laneLine = (n: Net, channel: number) => top[channel]! + 1 + n.lanes.get(channel)!.lane
  const down = (x: number, y1: number, y2: number): Line => ({ x1: x, x2: x, y1: Math.min(y1, y2), y2: Math.max(y1, y2) })
  const across = (y: number, x1: number, x2: number): Line => ({ y1: y, y2: y, x1: Math.min(x1, x2), x2: Math.max(x1, x2) })

  const paths: Layout['paths'] = []
  const dots: Layout['dots'] = []
  for (const n of nets) {
    const { row, column } = place.get(n.to)!
    const x = entrance(column)
    if (n.direct) {
      paths.push({ from: n.direct, to: n.to, lines: [down(x, top[row]!, boxLine(row))] })
      if (n.lanes.has(row)) dots.push({ x, y: laneLine(n, row) })
    }
    for (const from of n.from) {
      const source = place.get(from)!
      const start = laneLine(n, source.row + 1)
      const end = laneLine(n, row)
      const out = down(exit(source.column), top[source.row + 1]!, start)
      const arrive = down(x, end, boxLine(row))
      paths.push({ from, to: n.to, lines: source.row + 1 === row
        ? [out, across(start, exit(source.column), x), arrive]
        : [out, across(start, exit(source.column), trunkLine(n)), down(trunkLine(n), start, end), across(end, trunkLine(n), x), arrive] })
    }
  }
  for (const id of ids) {
    const { row, column } = place.get(id)!
    const ys = nets.filter((n) => n.from.includes(id)).map((n) => laneLine(n, row + 1))
    for (const y of ys) if (y < Math.max(...ys)) dots.push({ x: exit(column), y })
  }
  const heights = lanes.map((used, n) => {
    const last = used.length || (n > 0 && n < depth) ? '1.25rem' : '0.25rem'
    return '0.75rem '.repeat(used.length) + last + (n < depth ? ' auto ' : '')
  })
  return {
    boxes: ids.map((id) => ({ id, x: place.get(id)!.column * stride + 1, y: boxLine(place.get(id)!.row) })),
    lines: merge(paths.flatMap((p) => p.lines)),
    dots,
    arrows: nets.map((n) => ({ x: entrance(place.get(n.to)!.column), y: boxLine(place.get(n.to)!.row) })),
    paths,
    columns: '2.75rem 2.25rem 5rem 1.5rem '.repeat(width) + '0.75rem '.repeat(trunks.length),
    rows: heights.join(''),
  }
}

/** The row and column of each status. */
function places(f: Flow, ids: string[], next: Map<string, Set<string>>) {
  // Walk the moves from the start, then from what any status leads to, then the rest. What
  // comes later in this order is further down. Other moves lead back.
  const seen = new Set<string>()
  const level = new Map<string, number>()
  const start = f.moves.find((m) => m.type === 'INITIAL')?.toStatusReference
  const open = new Set(f.moves.filter((m) => m.type === 'GLOBAL').map((m) => m.toStatusReference))
  let part: string[] = []
  function visit(id: string) {
    if (seen.has(id) || !next.has(id)) return
    seen.add(id)
    for (const to of ids) if (next.get(id)!.has(to)) visit(to)
    part.unshift(id)
  }
  function settle(roots: string[], least: number) {
    const order: string[] = []
    for (const root of roots) {
      part = []
      visit(root)
      order.push(...part)
    }
    for (const id of order) level.set(id, Math.max(level.get(id) ?? 0, least))
    order.forEach((id, n) => {
      for (const to of order.slice(n + 1)) if (next.get(id)!.has(to)) level.set(to, Math.max(level.get(to)!, level.get(id)! + 1))
    })
  }
  settle(start === undefined ? [] : [start], 0)
  settle(ids.filter((id) => open.has(id)), 1)
  settle(ids, 1 + Math.max(-1, ...level.values()))

  const place = new Map<string, { row: number; column: number }>()
  let row = 0
  for (const l of [...new Set(level.values())].sort((a, b) => a - b)) {
    const members = ids.filter((id) => level.get(id) === l)
    members.forEach((id, n) => place.set(id, { row: row + Math.floor(n / perRow), column: n % perRow }))
    row += Math.ceil(members.length / perRow)
  }
  return place
}

/** Joins lines that lie on each other. */
function merge(lines: Line[]) {
  const out: Line[] = []
  const across = (l: Line) => l.y1 === l.y2
  const sorted = lines.filter((l) => l.x1 !== l.x2 || l.y1 !== l.y2).sort((a, b) =>
    Number(across(a)) - Number(across(b)) || (across(a) ? a.y1 - b.y1 || a.x1 - b.x1 : a.x1 - b.x1 || a.y1 - b.y1))
  for (const l of sorted) {
    const last = out.at(-1)
    if (last && across(last) === across(l) && (across(l) ? last.y1 === l.y1 && l.x1 <= last.x2 : last.x1 === l.x1 && l.y1 <= last.y2)) {
      last.x2 = Math.max(last.x2, l.x2)
      last.y2 = Math.max(last.y2, l.y2)
    } else out.push({ ...l })
  }
  return out
}
