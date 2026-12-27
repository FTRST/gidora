import { createApp, type App } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { i18n } from '../i18n'
import FileLimitsPage from './FileLimitsPage.vue'

vi.mock('../api/client', () => ({ api: { GET: vi.fn(), PUT: vi.fn() } }))

const MiB = 2 ** 20
const one = '/rest/gidora/1/project/{projectIdOrKey}/files'
const projects = [
  { id: '1', key: 'DEMO', name: 'Demo shop', deleted: false, used: 3 * MiB, limit: null },
  { id: '2', key: 'FULL', name: 'Full house', deleted: false, used: 5 * MiB, limit: 5 * MiB },
  { id: '3', key: 'GONE', name: 'Old shop', deleted: true, used: 9 * MiB, limit: null },
]
const list = () => ({ data: { defaultLimit: 8 * MiB, projects: structuredClone(projects) }, response: new Response() }) as never
const answer = (status: number) => ({ response: new Response(null, { status }) }) as never

let app: App
let root: HTMLElement
function mount() {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:all(.*)*', meta: { title: 'files.title' }, component: FileLimitsPage }] })
  root = document.body.appendChild(document.createElement('div'))
  app = createApp(FileLimitsPage).use(i18n).use(router)
  app.mount(root)
}
afterEach(() => {
  app.unmount()
  root.remove()
  vi.resetAllMocks()
})

const rows = () => [...root.querySelectorAll('li')]
const row = (key: string) => rows().find((li) => li.textContent?.includes(key))!
/** The default limit stands above the list. */
const top = () => root.querySelector('ul')!.previousElementSibling!
/** What an element says, without the marks that keep sizes together. */
const text = (el: Element) => el.textContent!.replace(/[\u2068\u2069]/g, '').replace(/\s+/g, ' ')

async function show() {
  vi.mocked(api.GET).mockResolvedValue(list())
  mount()
  await vi.waitFor(() => expect(rows()).toHaveLength(3))
}
const dialog = () => root.querySelector('dialog')!
/** Opens the dialog from the button in `within` and returns its field. */
async function edit(within: Element) {
  within.querySelector('button')!.click()
  return vi.waitFor(() => {
    const input = dialog().querySelector('input')
    expect(input).not.toBeNull()
    return input!
  })
}
function send(input: HTMLInputElement, typed: string) {
  input.value = typed
  input.dispatchEvent(new Event('input', { bubbles: true }))
  input.closest('form')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
}
const closed = () => vi.waitFor(() => expect(dialog().querySelector('form')).toBeNull())

it('lists every project with what its files use and the limit that applies', async () => {
  await show()
  expect(text(row('DEMO'))).toContain('Demo shop · DEMO')
  expect(text(row('DEMO'))).toContain('Used: 3 MB')
  expect(text(row('DEMO'))).toContain('8 MB, the default')
  expect(text(row('FULL'))).toContain('5 MB, its own limit')
  expect(text(top())).toContain('8 MB')
})

it('says in words when a project is at its limit or over it', async () => {
  await show()
  expect(text(row('DEMO'))).not.toContain('No room left')
  expect(text(row('FULL'))).toContain('No room left')
  expect(text(row('GONE'))).toContain('No room left')
})

it('marks a project in the trash and offers nothing to change its limit with', async () => {
  await show()
  expect(text(row('GONE'))).toContain('In the trash')
  expect(text(row('GONE'))).toContain('8 MB, the default')
  expect(row('GONE').querySelector('button')).toBeNull()
  expect(text(row('DEMO'))).not.toContain('In the trash')
  expect(row('DEMO').querySelector('button')).not.toBeNull()
})

it('gives a project its own limit in bytes and takes it away again', async () => {
  await show()
  vi.mocked(api.PUT).mockResolvedValue(answer(204))
  const demo = row('DEMO')
  send(await edit(demo), '20')
  await closed()
  expect(api.PUT).toHaveBeenLastCalledWith(one, { params: { path: { projectIdOrKey: '1' } }, body: { limit: 20 * MiB } })
  expect(text(demo)).toContain('20 MB, its own limit')

  const field = await edit(demo)
  expect(field.value).toBe('20')
  send(field, '')
  await closed()
  expect(api.PUT).toHaveBeenLastCalledWith(one, { params: { path: { projectIdOrKey: '1' } }, body: { limit: null } })
  expect(text(demo)).toContain('8 MB, the default')
})

it('sets the default limit, which fills projects without their own, and removes it', async () => {
  await show()
  vi.mocked(api.PUT).mockResolvedValue(answer(204))
  send(await edit(top()), '2')
  await closed()
  expect(api.PUT).toHaveBeenLastCalledWith('/rest/gidora/1/files', { body: { limit: 2 * MiB } })
  expect(text(row('DEMO'))).toContain('2 MB, the default')
  expect(text(row('DEMO'))).toContain('No room left')
  expect(text(row('FULL'))).toContain('5 MB, its own limit')

  send(await edit(top()), ' ')
  await closed()
  expect(api.PUT).toHaveBeenLastCalledWith('/rest/gidora/1/files', { body: { limit: null } })
  expect(text(top())).toContain('No limit')
  expect(text(row('DEMO'))).toContain('No limit, the default')
  expect(text(row('DEMO'))).not.toContain('No room left')
  expect(text(row('FULL'))).toContain('No room left')
})

it('asks for a whole number before it sends anything', async () => {
  await show()
  send(await edit(row('DEMO')), '1.5')
  await vi.waitFor(() => expect(text(dialog())).toContain('Enter a whole number of MiB'))
  expect(api.PUT).not.toHaveBeenCalled()
})

it('keeps the dialog open and says why when the server refuses', async () => {
  await show()
  const field = await edit(row('DEMO'))
  expect(text(dialog())).toContain('Demo shop · DEMO')
  vi.mocked(api.PUT).mockResolvedValueOnce(answer(403)).mockResolvedValueOnce(answer(404)).mockRejectedValueOnce(new Error())
  send(field, '4')
  await vi.waitFor(() => expect(text(dialog())).toContain('This could not be saved'))
  send(field, '4')
  await vi.waitFor(() => expect(text(dialog())).toContain('This project isn’t there any more'))
  send(field, '4')
  await vi.waitFor(() => expect(text(dialog())).toContain('This could not be saved'))
  expect(api.PUT).toHaveBeenCalledTimes(3)
  expect(dialog().querySelector('form')).not.toBeNull()
  expect(text(row('DEMO'))).toContain('8 MB, the default')
})

it('offers another try after a failure, and shows no list beside it', async () => {
  vi.mocked(api.GET).mockRejectedValueOnce(new Error()).mockResolvedValue(list())
  mount()
  await vi.waitFor(() => expect(text(root)).toContain('Something went wrong'))
  expect(rows()).toHaveLength(0)
  const again = [...root.querySelectorAll('button')].find((b) => b.textContent?.includes('Try again'))!
  again.click()
  await vi.waitFor(() => expect(rows()).toHaveLength(3))
  expect(text(root)).not.toContain('Something went wrong')
})
