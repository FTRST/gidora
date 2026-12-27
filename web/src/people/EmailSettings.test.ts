import { createPinia } from 'pinia'
import { createApp, h, type App } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { hasUnsaved } from '../app/unsaved'
import { i18n } from '../i18n'
import EmailSettings from './EmailSettings.vue'

vi.mock('../api/client', () => ({ api: { GET: vi.fn(), PUT: vi.fn(), POST: vi.fn(), use: vi.fn() } }))

const none = { server: '', from: '', commentText: false, signIn: 'none' }
let app: App
let root: HTMLElement
/** Lets an answer arrive and the page show it. */
const settle = () => new Promise((resolve) => setTimeout(resolve))
const box = () => root.querySelector<HTMLInputElement>('input[type=checkbox]')!
const save = () => root.querySelector<HTMLButtonElement>('button[type=submit]')!
const status = () => root.querySelector('form [role=status]')!.textContent
const textOf = (id: string | null) => document.getElementById(id!)?.textContent

/** Opens the page on a server that answers with these settings, or with none. */
async function show(settings?: object) {
  vi.mocked(api.GET).mockResolvedValue({ data: settings, response: { ok: !!settings } } as never)
  app = createApp({ render: () => h(EmailSettings) })
  app.use(i18n).use(createPinia()).mount(root)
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

it('offers the choice also without a mail server, off at first', async () => {
  await show(none)
  expect(api.GET).toHaveBeenCalledWith('/rest/gidora/1/email')
  expect(root.querySelector('dl')).toBeNull()
  expect(box().checked).toBe(false)
  expect(textOf(box().getAttribute('aria-labelledby'))).toBe('Put the text of comments in emails')
  expect(textOf(box().getAttribute('aria-describedby'))).toContain('leaves this server by email')
  expect(hasUnsaved()).toBe(false)
})

it('shows what was chosen before, below the mail server', async () => {
  await show({ server: 'smtp.example.com:587', from: 'Gidora <gidora@example.com>', commentText: true, signIn: 'password' })
  expect(root.querySelector('dl')?.textContent).toContain('smtp.example.com:587')
  expect(root.querySelector('dl')?.textContent).toContain('With a password')
  expect(box().checked).toBe(true)
})

it('says how Gidora signs in to the mail server', async () => {
  await show({ server: 'smtp.example.com:587', from: 'Gidora <gidora@example.com>', commentText: false, signIn: 'oauth' })
  expect(root.querySelector('dl')?.textContent).toContain('Sign-in')
  expect(root.querySelector('dl')?.textContent).toContain('With OAuth')
})

it('saves the choice and says so', async () => {
  await show(none)
  vi.mocked(api.PUT).mockResolvedValue({ response: { ok: true } } as never)
  box().click()
  expect(hasUnsaved()).toBe(true)
  expect(api.PUT).not.toHaveBeenCalled()
  save().click()
  await settle()
  expect(api.PUT).toHaveBeenCalledWith('/rest/gidora/1/email', { body: { commentText: true } })
  expect(status()).toBe('Settings saved.')
  expect(box().checked).toBe(true)
  expect(hasUnsaved()).toBe(false)
})

it('keeps the choice and says so when saving fails', async () => {
  await show({ ...none, commentText: true })
  vi.mocked(api.PUT).mockResolvedValueOnce({ response: { ok: false } } as never).mockRejectedValueOnce(new Error())
  box().click()
  for (const tries of [1, 2]) {
    save().click()
    await settle()
    expect(api.PUT).toHaveBeenCalledTimes(tries)
    expect(api.PUT).toHaveBeenLastCalledWith('/rest/gidora/1/email', { body: { commentText: false } })
    expect(status()).toBe('This could not be saved. Try again.')
    expect(box().checked).toBe(false)
    expect(hasUnsaved()).toBe(true)
  }
})

it('ignores a second click while the first is on its way, and keeps the button', async () => {
  await show(none)
  let answer!: (reply: unknown) => void
  vi.mocked(api.PUT).mockReturnValue(new Promise((resolve) => (answer = resolve)) as never)
  box().click()
  save().click()
  save().click()
  await settle()
  expect(api.PUT).toHaveBeenCalledTimes(1)
  expect(save().disabled).toBe(false)
  expect(save().getAttribute('aria-busy')).toBe('true')
  answer({ response: { ok: true } })
  await settle()
  expect(status()).toBe('Settings saved.')
  expect(save().getAttribute('aria-busy')).toBe('false')
})

it('offers to try again when the settings can’t be read', async () => {
  await show()
  expect(root.querySelector('input')).toBeNull()
  vi.mocked(api.GET).mockResolvedValue({ data: none, response: { ok: true } } as never)
  root.querySelector('button')!.click()
  await settle()
  expect(api.GET).toHaveBeenCalledTimes(2)
  expect(box().checked).toBe(false)
})
