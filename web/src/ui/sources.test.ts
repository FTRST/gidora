import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { actors } from './sources'

vi.mock('../api/client', () => ({ api: { GET: vi.fn() } }))
const get = vi.mocked(api.GET as unknown as (path: string) => Promise<{ data?: unknown }>)
afterEach(() => void vi.resetAllMocks())
const { signal } = new AbortController()

it('finds who changed something by their name now and by a whole former name, each once', async () => {
  get.mockImplementation(async (path) => ({
    data: path === '/rest/gidora/1/people' ? [{ user: { accountId: 'mei', displayName: 'Mei Tanaka' } }]
      : { records: [{ authorKey: 'mei', description: 'Mei' }, { authorKey: 'noam', description: 'Mei' }, { authorKey: 'noam', description: 'Mei' }] },
  }))
  expect(await actors('Mei', signal)).toEqual({ options: [
    { value: 'mei', label: 'Mei Tanaka', name: 'Mei Tanaka' }, { value: 'noam', label: 'Mei', name: 'Mei' },
  ], more: false })
})

it('fails rather than leave out what it could not read', async () => {
  get.mockImplementation(async (path) => (path === '/rest/gidora/1/people' ? { data: [] } : {}))
  await expect(actors('Mei', signal)).rejects.toThrow()
})
