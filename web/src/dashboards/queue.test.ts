import { expect, it } from 'vitest'
import { createQueue, sharedReads } from './queue'

function setup(most: number, pick: (waiting: number[]) => number | undefined | null = () => undefined) {
  const started: number[] = []
  const end = new Map<number, () => void>()
  const queue = createQueue(most, pick)
  const job = (id: number): [number, () => Promise<void>] => [id, () => {
    started.push(id)
    return new Promise((resolve) => end.set(id, resolve))
  }]
  const finish = async (id: number) => {
    end.get(id)!()
    await new Promise((resolve) => setTimeout(resolve))
  }
  return { started, finish, queue, job }
}

it('runs a few at a time, in order', async () => {
  const { started, finish, queue, job } = setup(2)
  queue.add([1, 2, 3, 4].map(job))
  expect(started).toEqual([1, 2])
  await finish(2)
  expect(started).toEqual([1, 2, 3])
})

it('asks again each time which one is next', async () => {
  let wanted = 3
  const { started, finish, queue, job } = setup(1, (ids) => ids.find((id) => id === wanted))
  queue.add([1, 2, 3, 4].map(job))
  wanted = 4
  await finish(3)
  await finish(4)
  expect(started).toEqual([3, 4, 1])
})

it('forgets what still waits', async () => {
  const { started, finish, queue, job } = setup(1)
  queue.add([1, 2].map(job))
  queue.clear()
  await finish(1)
  expect(started).toEqual([1])
})

it('shares reads for one refresh and forgets failures', async () => {
  const read = sharedReads()
  let calls = 0
  const load = () => read(['history', 1], async () => ++calls)
  expect(await Promise.all([load(), load()])).toEqual([1, 1])
  expect(await load()).toBe(1)
  await expect(read(['history', 2], async () => { throw new Error() })).rejects.toThrow()
  expect(await read(['history', 2], async () => ++calls)).toBe(2)
  expect(await sharedReads()(['history', 1], async () => ++calls)).toBe(3)
})

it('can leave the queue idle until a gadget comes near the screen', () => {
  let near: number | null = null
  const { started, queue, job } = setup(1, () => near)
  queue.add([1, 2].map(job))
  expect(started).toEqual([])
  near = 2
  queue.resume()
  expect(started).toEqual([2])
})
