import { expect, it } from 'vitest'
import { inColumn, place, type Card, type Column, type Status } from './moves'

const [todo, doing, review, done] = ['1', '2', '7', '3'].map((id) => ({ id, name: 'Status ' + id }) as Status)
const first: Column = { id: '1', name: 'First', statuses: [todo!] }
const work: Column = { id: '2', name: 'Work', statuses: [doing!, review!] }
const cards = [['a', todo], ['b', doing], ['c', done], ['d', review]].map(([id, status]) => ({ id, fields: { status } }) as Card)
const [a, b, c, d] = cards
const ids = (list: Card[]) => list.map((card) => card.id).join('')

it('a column shows the issues of all its statuses, in the board’s order', () => {
  expect(ids(inColumn(cards, work))).toBe('bd')
  expect(ids(inColumn(cards, { ...work, statuses: [] }))).toBe('')
})

it('moving within a column keeps the status', () => {
  const { to, ordered, rank } = place(cards, { card: d!, column: work, index: 0 })
  expect(to).toBeUndefined()
  expect(ids(ordered)).toBe('adbc')
  expect(rank).toEqual({ rankBeforeIssue: 'b' })
})

it('another status in the same column changes the status and leaves the order', () => {
  const { to, ordered, rank } = place(cards, { card: b!, column: work, index: 0, status: review })
  expect(to).toBe(review)
  expect(ids(ordered)).toBe('abcd')
  expect(ordered[1]!.fields!.status).toBe(review)
  expect(rank).toBeUndefined()
})

it('sub-tasks move with their parent, and nothing gets between them', () => {
  const sub = (id: string, parent: string) => ({ id, fields: { status: todo, issuetype: { hierarchyLevel: -1 }, parent: { id: parent } } }) as Card
  const plain = (id: string) => ({ id, fields: { status: todo, issuetype: { hierarchyLevel: 0 }, parent: { id: 'epic' } } }) as Card
  const all = [plain('a'), sub('1', 'a'), sub('2', 'a'), plain('b'), sub('3', 'b'), plain('c')]
  const order = (n: number, index: number) => {
    const { ordered, rank } = place(all, { card: all[n]!, column: first, index })
    return [ids(ordered), rank && Object.values(rank)[0]]
  }
  expect(order(0, 3)).toEqual(['a12b3c', '3'])
  expect(order(0, 4)).toEqual(['b3a12c', 'c'])
  expect(order(0, 5)).toEqual(['b3ca12', 'c'])
  expect(order(0, 1)).toEqual(['a12b3c', 'b'])
  expect(order(5, 1)).toEqual(['ca12b3', '1'])
  expect(order(3, 2)).toEqual(['b3a12c', '2'])
})

it('takes the chosen status, or the first one of the column', () => {
  expect(place(cards, { card: a!, column: work, index: 2, status: review })).toMatchObject({ to: review, rank: { rankAfterIssue: 'd' } })
  expect(place(cards, { card: a!, column: work, index: 0 }).to).toBe(doing)
  expect(place(cards, { card: c!, column: first, index: 1 })).toMatchObject({ to: todo, rank: { rankAfterIssue: 'a' } })
})

it('moving to a sprint keeps the status and places the issue there', () => {
  const sprint: Column = { id: 'sprint-5', name: 'Week 1', statuses: [], place: 5 }
  const backlog: Column = { id: 'sprint-0', name: 'Backlog', statuses: [], place: 0 }
  const planned = cards.map((card, n) => ({ ...card, place: n < 2 ? 5 : 0 }))
  expect(ids(inColumn(planned, sprint))).toBe('ab')
  const { to, ordered, rank } = place(planned, { card: planned[2]!, column: sprint, index: 1 })
  expect(to).toBeUndefined()
  expect(ids(inColumn(ordered, sprint))).toBe('acb')
  expect(ids(inColumn(ordered, backlog))).toBe('d')
  expect(rank).toEqual({ rankBeforeIssue: 'b' })
  const alone = place(planned.slice(2), { card: planned[2]!, column: sprint, index: 0 })
  expect(alone.rank).toBeUndefined()
  expect(alone.ordered).toMatchObject([{ id: 'c', place: 5 }, { id: 'd', place: 0 }])
})
