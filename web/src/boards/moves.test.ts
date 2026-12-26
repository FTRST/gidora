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

it('takes the chosen status, or the first one of the column', () => {
  expect(place(cards, { card: a!, column: work, index: 2, status: review })).toMatchObject({ to: review, rank: { rankAfterIssue: 'd' } })
  expect(place(cards, { card: a!, column: work, index: 0 }).to).toBe(doing)
  expect(place(cards, { card: c!, column: first, index: 1 })).toMatchObject({ to: todo, rank: { rankAfterIssue: 'a' } })
})
