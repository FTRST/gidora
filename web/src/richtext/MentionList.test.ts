import { createPinia } from 'pinia'
import { createApp, h, nextTick, ref, watch } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { i18n } from '../i18n'
import MentionList from './MentionList.vue'

vi.mock('../api/client', () => ({ api: { GET: vi.fn() } }))
const get = vi.mocked(api.GET as unknown as (path: string, init: { params: { query: object } }) => Promise<{ data: unknown }>)

const ada = { accountId: 'ada', displayName: 'Ada Bello' }
const team = { groupId: 'team', name: 'Team', tooLarge: false }
const crowd = { groupId: 'crowd', name: 'Crowd', tooLarge: true }

beforeEach(() => void vi.useFakeTimers())
afterEach(() => {
  vi.useRealTimers()
  vi.resetAllMocks()
})

/** Shows the list for what was typed, with these people and groups as the server's answer. */
async function open(people: object[], groups: object[], query = '') {
  get.mockImplementation(async (path) => ({ data: path.includes('/group/') ? groups : people }))
  const list = ref<InstanceType<typeof MentionList>>()
  const chosen: unknown[] = []
  const root = document.createElement('div')
  const props = { ref: list, place: { issueKey: 'DEMO-1' }, query, left: 0, top: 0, onChoose: (choice: unknown) => void chosen.push(choice) }
  createApp({ render: () => h(MentionList, props) }).use(i18n).use(createPinia()).mount(root)
  // It asks once the typing has paused, and is shown when the answer is there.
  await vi.advanceTimersByTimeAsync(150)
  await new Promise<void>((done) => watch(() => list.value?.shown, (shown) => shown && done(), { immediate: true }))
  await nextTick()
  const options = () => [...root.querySelectorAll<HTMLElement>('[role=option]')]
  const selected = () => options().findIndex((option) => option.getAttribute('aria-selected') === 'true')
  return { root, list: list.value!, chosen, options, selected }
}

it('lists people first and then groups, and says in words which are groups', async () => {
  const { root, options } = await open([ada], [team, crowd], 'a')
  expect(options().map((option) => [option.querySelector('bdi')!.textContent, option.querySelector('span')?.textContent])).toEqual([
    ['Ada Bello', undefined],
    ['Team', 'Group'],
    ['Crowd', 'Group, too large: a mention would tell too many people'],
  ])
  expect(options().map((option) => option.getAttribute('aria-disabled'))).toEqual([null, null, 'true'])
  expect(root.querySelector('[role=listbox]')!.getAttribute('aria-label')).toBe('People and groups to mention')
  expect(root.querySelector('[role=status]')!.textContent).toBe('Matches: 3. Use the arrow keys to choose.')
  const asked = { issueKey: 'DEMO-1', query: 'a', maxResults: 8 }
  expect(get.mock.calls.map(([path, init]) => [path, init.params.query])).toEqual([
    ['/rest/api/3/user/viewissue/search', asked],
    ['/rest/gidora/1/group/mention/search', asked],
  ])
})

it('chooses people and groups with the keys, but not a group that is too large', async () => {
  const { list, chosen, options, selected } = await open([ada], [crowd, team])
  expect(selected()).toBe(0)
  expect(list.press('Enter')).toBe(true)
  expect(chosen).toEqual([{ id: 'ada', name: 'Ada Bello' }])

  expect(list.press('ArrowDown')).toBe(true)
  await nextTick()
  expect(selected()).toBe(1)
  expect(list.active).toBe(options()[1]!.id)
  // The keys are used up, so that Enter doesn't break the line. Nothing is chosen.
  expect([list.press('Enter'), list.press('Tab')]).toEqual([true, true])
  options()[1]!.click()
  expect(chosen).toHaveLength(1)

  list.press('ArrowDown')
  expect(list.press('Tab')).toBe(true)
  expect(chosen[1]).toEqual({ id: 'team', name: 'Team', tooLarge: false })
  options()[2]!.click()
  expect(chosen).toHaveLength(3)

  // The arrows go round, and other keys are left to the text.
  list.press('ArrowDown')
  await nextTick()
  expect(selected()).toBe(0)
  list.press('ArrowUp')
  await nextTick()
  expect(selected()).toBe(2)
  expect(list.press('a')).toBe(false)
})

it('starts at the first choice that can be made', async () => {
  const { list, chosen, selected } = await open([], [crowd, team])
  expect(selected()).toBe(1)
  list.press('Enter')
  expect(chosen).toEqual([{ id: 'team', name: 'Team', tooLarge: false }])
})

it('says so when nobody and no group matches', async () => {
  const { root, list, options } = await open([], [])
  expect(options()).toEqual([])
  expect(root.querySelector('[role=status]')!.textContent).toBe('No one who can see this matches.')
  expect(list.press('Enter')).toBe(false)
})
