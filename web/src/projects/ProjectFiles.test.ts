import { createPinia } from 'pinia'
import { createApp, type App } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { i18n } from '../i18n'
import { useSessionStore } from '../stores/session'
import ProjectFiles from './ProjectFiles.vue'

vi.mock('../api/client', () => ({ api: { GET: vi.fn(), use: vi.fn() } }))

const MiB = 2 ** 20
const found = (use: object) => ({ data: use, response: new Response() }) as never
const refused = (status: number) => ({ response: new Response(null, { status }) }) as never

let app: App
let root: HTMLElement
function mount(administrator = false) {
  const pinia = createPinia()
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:all(.*)*', meta: { title: 'files.title' }, component: { render: () => null } }] })
  root = document.body.appendChild(document.createElement('div'))
  app = createApp(ProjectFiles, { project: '10000' }).use(i18n).use(pinia).use(router)
  useSessionStore(pinia).administrator = administrator
  app.mount(root)
}
// The session knows the language, and would take the browser's.
beforeEach(() => localStorage.setItem('gidora.locale', 'en'))
afterEach(() => {
  app.unmount()
  root.remove()
  vi.resetAllMocks()
})
/** What the page says, without the marks that keep sizes together. */
const text = () => root.textContent!.replace(/[\u2068\u2069]/g, '').replace(/\s+/g, ' ')

it.each([
  [{ used: 3 * MiB, limit: 8 * MiB, own: true }, 'Limit: 8 MB, its own limit'],
  [{ used: 3 * MiB, limit: 8 * MiB, own: false }, 'Limit: 8 MB, the default'],
  [{ used: 3 * MiB, limit: null, own: false }, 'No limit applies to this project.'],
])('shows what the files use and the limit that applies: %j', async (use, limit) => {
  vi.mocked(api.GET).mockResolvedValue(found(use))
  mount()
  await vi.waitFor(() => expect(text()).toContain('Used: 3 MB'))
  expect(api.GET).toHaveBeenCalledWith('/rest/gidora/1/project/{projectIdOrKey}/files', { params: { path: { projectIdOrKey: '10000' } } })
  expect(text()).toContain(limit)
  expect(text()).not.toContain('No room left')
  // Nothing to change it with, and no link to where only administrators can.
  expect(root.querySelector('input, button, a')).toBeNull()
})

it.each([8, 9])('says in words that nothing fits when %i of 8 MiB are used', async (used) => {
  vi.mocked(api.GET).mockResolvedValue(found({ used: used * MiB, limit: 8 * MiB, own: false }))
  mount()
  await vi.waitFor(() => expect(text()).toContain('No room left'))
  expect(text()).toContain('To make room, delete files')
})

it('links server administrators to the page where they set limits', async () => {
  vi.mocked(api.GET).mockResolvedValue(found({ used: 0, limit: null, own: false }))
  mount(true)
  await vi.waitFor(() => expect(root.querySelector('a')).not.toBeNull())
  expect(root.querySelector('a')!.getAttribute('href')).toBe('/file-limits')
})

it.each([403, 404])('shows nothing to someone who gets a %i', async (status) => {
  vi.mocked(api.GET).mockResolvedValue(refused(status))
  mount()
  await vi.waitFor(() => expect(root.querySelector('section')).toBeNull())
  expect(text()).toBe('')
})

it('offers another try after a failure', async () => {
  vi.mocked(api.GET).mockResolvedValueOnce(refused(500)).mockResolvedValue(found({ used: 3 * MiB, limit: null, own: false }))
  mount()
  await vi.waitFor(() => expect(text()).toContain('Something went wrong'))
  expect(text()).not.toContain('Used')
  root.querySelector('button')!.click()
  await vi.waitFor(() => expect(text()).toContain('Used: 3 MB'))
  expect(text()).not.toContain('Something went wrong')
})
