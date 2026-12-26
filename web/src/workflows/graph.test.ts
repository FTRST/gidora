import { expect, it } from 'vitest'
import { definition, destinations, graph, nextMove, reachable, type Status } from './graph'

const statuses: Status[] = ['a', 'b', 'c'].map(id => ({ id, name: id, statusCategory: 'DONE' }))
const flow = graph({
  id: 'flow', name: 'Release', version: { versionNumber: 3 },
  statuses: statuses.map(s => ({ statusReference: s.id })),
  transitions: [
    { id: '0', name: 'Create', type: 'INITIAL', toStatusReference: 'a' },
    { id: '9223372036854775807', name: 'Ship', type: 'DIRECTED', toStatusReference: 'c', links: [{ fromStatusReference: 'b' }] },
    { id: '1', name: 'Return', type: 'DIRECTED', toStatusReference: 'b', links: [{ fromStatusReference: 'c' }] },
  ],
}, statuses)

it('needs a path into a cycle and omits moves to the current status', () => {
  expect([...reachable(flow)]).toEqual(['a'])
  const global = nextMove(flow, statuses[1]!)
  const connected = { ...flow, moves: [...flow.moves, global] }
  expect([...reachable(connected)]).toEqual(['a', 'b', 'c'])
  expect(destinations(connected, 'b')).toEqual([statuses[2]])
  expect(destinations(connected, 'c')).toEqual([statuses[1]])
})

it('preserves parallel move identities and names across a round trip', () => {
  const extra = nextMove(flow, statuses[2]!)
  const result = definition({ ...flow, moves: [...flow.moves, extra] })
  expect(result.transitions.filter(m => m.toStatusReference === 'c').map(m => [m.id, m.name])).toEqual([
    ['9223372036854775807', 'Ship'], ['2', 'c'],
  ])
})
