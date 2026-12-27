import { expect, it } from 'vitest'
import { columns, moves, type Gadget } from './arrange'

const gadget = (id: number, column: number, row: number): Gadget => ({ id, title: 'Text', color: 'blue', moduleKey: 'gidora:text', position: { column, row } })
// 1 and 2 in the first column, 3 in the last one.
const some = [gadget(3, 2, 0), gadget(2, 0, 1), gadget(1, 0, 0)]

it('groups by column and keeps an empty one between two others', () => {
  expect(columns(some).map((c) => c.map((g) => g.id))).toEqual([[1, 2], [], [3]])
  expect(columns([])).toEqual([[]])
})

it('moves within a column and to the ones beside it', () => {
  expect(moves(some, 1, false)).toEqual({ down: { column: 0, row: 1 }, after: { column: 1, row: 0 } })
  expect(moves(some, 2, false)).toEqual({ up: { column: 0, row: 0 }, after: { column: 1, row: 0 } })
  expect(moves(some, 3, false)).toEqual({ before: { column: 1, row: 0 } })
})

it('keeps the height when the next column is long enough', () => {
  const two = [gadget(1, 0, 0), gadget(2, 0, 1), gadget(3, 1, 0), gadget(4, 1, 1), gadget(5, 1, 2)]
  expect(moves(two, 2, false).after).toEqual({ column: 1, row: 1 })
  expect(moves(two, 5, false).before).toEqual({ column: 0, row: 2 })
})

it('passes from one column into the next where they are below each other', () => {
  expect(moves(some, 2, true)).toEqual({ up: { column: 0, row: 0 }, down: { column: 2, row: 1 } })
  expect(moves(some, 3, true)).toEqual({ up: { column: 0, row: 1 } })
  expect(moves(some, 1, true)).toEqual({ down: { column: 0, row: 1 } })
})

it('offers nothing for one gadget in a narrow window, or for one that is gone', () => {
  expect(moves([gadget(1, 0, 0)], 1, true)).toEqual({})
  expect(moves(some, 9, false)).toEqual({})
})
