import { expect, it } from 'vitest'
import { isFull, toBytes, toMiB } from './files'

const MiB = 2 ** 20

it.each<[string, number | null | undefined]>([
  ['500', 500 * MiB],
  [' 7 ', 7 * MiB],
  ['0', 0],
  ['8589934591', 8589934591 * MiB],
  ['', null],
  ['  ', null],
  ['1.5', undefined],
  ['-1', undefined],
  ['1e3', undefined],
  ['ten', undefined],
  // More bytes than a number holds exactly.
  ['8589934592', undefined],
])('reads %j MiB as %j bytes', (typed, bytes) => expect(toBytes(typed)).toBe(bytes))

it.each<[number | null, string]>([
  [null, ''],
  [0, '0'],
  [500 * MiB, '500'],
  // Not whole MiB, as only the API can set it.
  [10, '1'],
  [MiB + 1, '2'],
])('starts the field for %j bytes with %j', (bytes, typed) => expect(toMiB(bytes)).toBe(typed))

it('calls a project full at its limit and over it, never without one', () => {
  expect(isFull(10, 10)).toBe(true)
  expect(isFull(11, 10)).toBe(true)
  expect(isFull(0, 0)).toBe(true)
  expect(isFull(9, 10)).toBe(false)
  expect(isFull(10 ** 12, null)).toBe(false)
})
