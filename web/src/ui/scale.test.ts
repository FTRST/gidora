import { expect, it } from 'vitest'
import { scale } from './scale'

it('has round steps with room for every value', () => {
  expect(scale([0, 7, 10])).toEqual([0, 5, 10])
  expect(scale([12, 13])).toEqual([0, 5, 10, 15])
  expect(scale([1000])).toEqual([0, 500, 1000])
  expect(scale([-3, 4])).toEqual([-4, -2, 0, 2, 4])
})

it('has whole steps for whole numbers only', () => {
  expect(scale([0, 2])).toEqual([0, 1, 2])
  expect(scale([0.3])).toEqual([0, 0.1, 0.2, 0.3])
})

it('has an axis without any values', () => {
  expect(scale([])).toEqual([0, 1])
  expect(scale([0, 0])).toEqual([0, 1])
})
