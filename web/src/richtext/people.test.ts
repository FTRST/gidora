import { createPinia, setActivePinia } from 'pinia'
import { createApp, h, nextTick, watch } from 'vue'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { i18n } from '../i18n'
import type { Doc } from './doc'
import { findGroups, usePeople } from './people'
import RichText from './RichText'

vi.mock('../api/client', () => ({ api: { GET: vi.fn(), use: vi.fn() } }))
const get = vi.mocked(api.GET as unknown as (path: string, init: { params: { query: object } }) => Promise<{ data: unknown }>)
afterEach(() => void vi.resetAllMocks())

const mention = (id: string, text: string) => ({ type: 'mention', attrs: { id, text } })

it('shows the current names of people and groups, and the saved name of what neither request knows', async () => {
  // Mei and the group have new names. Nobody knows the third ID: the group is gone.
  get.mockImplementation(async (path) => ({
    data: { values: path === '/rest/api/3/user/bulk' ? [{ accountId: 'mei', displayName: 'Mei Tanaka' }] : [{ groupId: 'team', name: 'Support' }] },
  }))
  const pinia = createPinia()
  setActivePinia(pinia)
  const doc = { type: 'doc', version: 1, content: [{ type: 'paragraph', content: [mention('mei', '@Old name'), mention('team', '@Team'), mention('gone', '@Deleted group')] }] } as unknown as Doc
  const root = document.createElement('div')
  createApp({ render: () => h(RichText, { doc }) }).use(i18n).use(pinia).mount(root)
  const shown = () => [...root.querySelectorAll('[data-mention]')].map((part) => part.textContent)
  expect(shown()).toEqual(['@Old name', '@Team', '@Deleted group'])

  const people = usePeople()
  await new Promise<void>((done) => watch(() => people.nameOf('team'), (name) => name && done(), { immediate: true }))
  await nextTick()
  expect(shown()).toEqual(['@Mei Tanaka', '@Support', '@Deleted group'])
  // One request for people and one for groups, however many are mentioned.
  const ids = ['mei', 'team', 'gone']
  expect(get.mock.calls.map(([path, init]) => [path, init.params.query])).toEqual([
    ['/rest/api/3/user/bulk', { accountId: ids, maxResults: 50 }],
    ['/rest/api/3/group/bulk', { groupId: ids, maxResults: 50 }],
  ])
})

it('finds the groups that a text can mention where it is', async () => {
  get.mockResolvedValue({ data: [{ groupId: 'team', name: 'Team', tooLarge: true }] })
  const { signal } = new AbortController()
  expect(await findGroups({ projectKey: 'DEMO' }, 'te', signal)).toEqual([{ id: 'team', name: 'Team', tooLarge: true }])
  expect(get).toHaveBeenCalledWith('/rest/gidora/1/group/mention/search', { params: { query: { projectKey: 'DEMO', query: 'te', maxResults: 8 } }, signal })
})
