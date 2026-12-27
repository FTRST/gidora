import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { useSessionStore } from '../stores/session'
import { useNotificationCount } from './count'
import { hearNews } from './live'

vi.mock('../api/client', () => ({ api: { GET: vi.fn(), use: vi.fn() } }))
vi.mock('./live', () => ({ hearNews: vi.fn(() => () => {}) }))

beforeEach(() => {
  setActivePinia(createPinia())
  vi.useFakeTimers()
})

afterEach(() => {
  useNotificationCount().$dispose()
  vi.useRealTimers()
  vi.resetAllMocks()
})

it('backs off after a failure and returns to one minute after success', async () => {
  vi.mocked(api.GET).mockRejectedValueOnce(new Error()).mockResolvedValue({ data: { count: 7 }, response: new Response() })
  useSessionStore().status = 'signedIn'
  const store = useNotificationCount()
  await vi.advanceTimersByTimeAsync(60_000)
  expect(api.GET).toHaveBeenCalledTimes(1)
  await vi.advanceTimersByTimeAsync(60_000)
  expect(store.count).toBe(7)
  await vi.advanceTimersByTimeAsync(60_000)
  expect(api.GET).toHaveBeenCalledTimes(3)
})

it('serializes refreshes and ignores a reply after sign-out', async () => {
  const session = useSessionStore()
  session.status = 'signedOut'
  const store = useNotificationCount()
  expect(api.GET).not.toHaveBeenCalled()
  let finish!: () => void
  vi.mocked(api.GET).mockImplementation(() => new Promise((resolve) => {
    finish = () => resolve({ data: { count: 3 }, response: new Response() })
  }))
  session.status = 'signedIn'
  await nextTick()
  void store.refresh()
  void store.refresh()
  await vi.advanceTimersByTimeAsync(120_000)
  expect(api.GET).toHaveBeenCalledTimes(1)
  finish()
  await vi.advanceTimersByTimeAsync(0)
  expect(api.GET).toHaveBeenCalledTimes(2)
  session.status = 'signedOut'
  await nextTick()
  finish()
  await vi.advanceTimersByTimeAsync(600_000)
  expect(store.count).toBeUndefined()
  expect(api.GET).toHaveBeenCalledTimes(2)
})

it('asks rarely while it hears news, and each minute without', async () => {
  vi.mocked(hearNews).mockReturnValue(() => {})
  vi.mocked(api.GET).mockResolvedValue({ data: { count: 1 }, response: new Response() })
  const session = useSessionStore()
  session.user = { accountId: 'ada' } as typeof session.user
  session.status = 'signedIn'
  useNotificationCount()
  const [account, changed, connected] = vi.mocked(hearNews).mock.calls[0]!
  expect(account).toBe('ada')
  await vi.advanceTimersByTimeAsync(0)
  connected(true)
  await vi.advanceTimersByTimeAsync(599_999)
  expect(api.GET).toHaveBeenCalledTimes(1)
  await vi.advanceTimersByTimeAsync(1)
  expect(api.GET).toHaveBeenCalledTimes(2)
  changed()
  await vi.advanceTimersByTimeAsync(0)
  expect(api.GET).toHaveBeenCalledTimes(3)
  connected(false)
  await vi.advanceTimersByTimeAsync(60_000)
  expect(api.GET).toHaveBeenCalledTimes(4)
})
