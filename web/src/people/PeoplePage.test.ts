import { createPinia, setActivePinia } from 'pinia'
import { createApp, h, type App } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { i18n } from '../i18n'
import { useSessionStore } from '../stores/session'
import PeoplePage from './PeoplePage.vue'

vi.mock('../api/client', () => ({ api: { GET: vi.fn(), POST: vi.fn(), use: vi.fn() } }))

const person = (id: string, displayName: string, active = true) => ({
  user: { accountId: `user-${id}`, displayName, emailAddress: `${id}@example.com`, active }, administrator: false, oidcLinked: false,
})
const invitation = '/rest/gidora/1/people/{accountId}/invitation'
let app: App
let root: HTMLElement
/** Lets answers arrive and the page show them. */
const settle = () => new Promise((resolve) => setTimeout(resolve))
const named = (within: ParentNode, name: string) => [...within.querySelectorAll('button')].find((b) => b.textContent === name)
const row = (name: string) => [...root.querySelectorAll('li')].find((li) => li.textContent?.includes(name))!
const dialog = () => root.querySelector('dialog')!
const status = () => dialog().querySelector('[role=status]')?.textContent

/** Opens the page on a server with Ada and with Sam, who is deactivated. It takes
 * every invitation. Without `passwords` it fails to say whether it has them, and
 * it says so only after `said`. `listed` is whether someone who was just added can be found. */
async function show(passwords: boolean | undefined, email: boolean, listed = true, said: Promise<void> = Promise.resolve()) {
  const people = [person('ada', 'Ada Bello'), person('sam', 'Sam Former', false)]
  vi.mocked(api.GET).mockImplementation((async (path: string, options?: { params: { query: { query: string } } }) => {
    if (path === '/rest/gidora/1/people') return { data: people.filter((p) => p.user.emailAddress.includes(options!.params.query.query)) }
    await said
    if (passwords === undefined) throw new Error()
    return { data: { passwords, providers: [] } }
  }) as never)
  vi.mocked(api.POST).mockImplementation((async (path: string) => {
    if (path !== '/rest/gidora/1/people') return { response: { ok: true, status: 204 } }
    if (listed) people.push(person('rin', 'Rin Sato'))
    return { data: { token: passwords ? 'secret' : '' }, response: { ok: true, status: 200 } }
  }) as never)
  const pinia = createPinia()
  setActivePinia(pinia)
  useSessionStore().email = email
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:path(.*)*', component: { render: () => null } }] })
  await router.push('/people')
  app = createApp({ render: () => h(PeoplePage) })
  app.use(router).use(i18n).use(pinia).mount(root)
  await settle()
}

function type(input: HTMLInputElement, text: string) {
  input.value = text
  input.dispatchEvent(new Event('input'))
}
/** Adds Rin with the dialog. */
async function add() {
  named(root, 'Add person')!.click()
  await settle()
  const [name, email] = dialog().querySelectorAll('input')
  type(name!, 'Rin Sato')
  type(email!, 'rin@example.com')
  dialog().querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
  await settle()
}

beforeEach(() => {
  localStorage.setItem('gidora.locale', 'en')
  root = document.body.appendChild(document.createElement('div'))
})

afterEach(() => {
  app.unmount()
  root.remove()
  vi.resetAllMocks()
})

it.each([[true, true], [true, false], [false, false]])('offers a password link in the list with passwords %s and email %s', async (passwords, email) => {
  await show(passwords, email)
  expect(named(row('Ada Bello'), 'Reset password')).toBeTruthy()
  expect(named(root, 'Send invitation')).toBeUndefined()
})

it('offers a password link when the server fails to say whether it has passwords', async () => {
  await show(undefined, true)
  expect(api.GET).toHaveBeenCalledWith('/rest/gidora/1/oidc')
  expect(named(row('Ada Bello'), 'Reset password')).toBeTruthy()
  expect(named(root, 'Send invitation')).toBeUndefined()
})

it('shows people once it knows whether passwords are on, so that no row offers the wrong one first', async () => {
  let say!: () => void
  await show(false, true, true, new Promise<void>((resolve) => (say = resolve)))
  expect(root.querySelector('li')).toBeNull()
  say()
  await settle()
  expect(named(row('Ada Bello'), 'Send invitation')).toBeTruthy()
  expect(named(root, 'Reset password')).toBeUndefined()
})

it('offers an invitation in its place while passwords are off, to people who can sign in', async () => {
  await show(false, true)
  expect(named(root, 'Reset password')).toBeUndefined()
  expect(named(row('Sam Former'), 'Send invitation')).toBeUndefined()
  const invite = named(row('Ada Bello'), 'Send invitation')!
  expect(invite.getAttribute('aria-describedby')).toBe('person-user-ada email-user-ada')
  invite.click()
  await settle()
  expect(dialog().open).toBe(true)
  expect(dialog().querySelector('h2')?.textContent).toBe('Send invitation')
  expect(dialog().textContent).toContain('Ada Bello · ada@example.com')
  expect(dialog().textContent).toContain('this person needs no password link')
  expect(api.POST).not.toHaveBeenCalled()

  named(dialog(), 'Send by email')!.click()
  await settle()
  expect(api.POST).toHaveBeenCalledTimes(1)
  expect(api.POST).toHaveBeenCalledWith(invitation, { params: { path: { accountId: 'user-ada' } } })
  expect(status()).toBe('The mail server accepted the message to ada@example.com.')

  // The answer goes away with the dialog, so the next one is not mistaken for it.
  named(dialog(), 'Close')!.click()
  await settle()
  expect(dialog().open).toBe(false)
  named(row('Ada Bello'), 'Send invitation')!.click()
  await settle()
  expect(dialog().open).toBe(true)
  expect(status()).toBe('')
})

it('offers the invitation after adding a person while passwords are off', async () => {
  await show(false, true)
  await add()
  expect(api.POST).toHaveBeenCalledWith('/rest/gidora/1/people', { body: { name: 'Rin Sato', email: 'rin@example.com', administrator: false } })
  expect(dialog().open).toBe(true)
  expect(dialog().querySelector('form')).toBeNull()
  expect(dialog().textContent).toContain('Rin Sato · rin@example.com')
  expect(document.activeElement).toBe(dialog().querySelector('[data-invitation]'))
  expect(api.POST).toHaveBeenCalledTimes(1)

  named(dialog(), 'Send by email')!.click()
  await settle()
  expect(api.POST).toHaveBeenLastCalledWith(invitation, { params: { path: { accountId: 'user-rin' } } })
  expect(status()).toBe('The mail server accepted the message to rin@example.com.')

  // The X asks before it throws something away. Here nothing is left to lose.
  dialog().querySelector<HTMLElement>('header button')!.click()
  await settle()
  expect(dialog().open).toBe(false)
})

it.each([
  ['email is not set up', false, true],
  ['the new account can’t be found', true, false],
])('just closes after adding a person when %s', async (_why, email, listed) => {
  await show(false, email, listed)
  await add()
  expect(dialog().open).toBe(false)
  expect(api.POST).toHaveBeenCalledTimes(1)
  expect(Boolean(row('Rin Sato'))).toBe(listed)
})

it('still shows the password link after adding a person while passwords are on', async () => {
  await show(true, true)
  await add()
  expect(dialog().open).toBe(true)
  expect(dialog().querySelector<HTMLInputElement>('[data-password-link]')?.value).toMatch(/\/password#secret$/)
  expect(dialog().querySelector('[data-invitation]')).toBeNull()
  named(dialog(), 'Send by email')!.click()
  await settle()
  expect(api.POST).toHaveBeenLastCalledWith('/rest/gidora/1/email/password-link', { body: { token: 'secret' } })
})
