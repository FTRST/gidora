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

it('keeps who can make a move, and sends no condition for everyone', () => {
  const [, ship, back] = flow.moves
  const who = ['10000', '2', 'allow-assignee', 'allow-reporter']
  const sent = definition({ ...flow, moves: [{ ...ship!, who }, back!] })
  expect(sent.transitions[0]).not.toHaveProperty('who')
  expect(sent.transitions[0]!.conditions).toEqual({ operation: 'ANY', conditions: [{
    ruleKey: 'system:restrict-issue-transition', parameters: { roleIds: '10000,2', accountIds: 'allow-assignee,allow-reporter' },
  }] })
  expect(sent.transitions[1]).not.toHaveProperty('conditions')
  const saved = { id: 'flow', name: 'Release', version: { versionNumber: 4 }, statuses: sent.statuses, transitions: sent.transitions }
  expect(graph(saved, statuses).moves.map(m => m.who)).toEqual([who, []])
})

it('leaves out the parameters that name nobody', () => {
  const only = (who: string[]) => definition({ ...flow, moves: [{ ...flow.moves[1]!, who }] }).transitions[0]!.conditions!.conditions[0]!.parameters
  expect(only(['2'])).toEqual({ roleIds: '2' })
  expect(only(['allow-reporter'])).toEqual({ accountIds: 'allow-reporter' })
})
