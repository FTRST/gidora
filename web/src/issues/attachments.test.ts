import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { i18n, languages, loadLanguage } from '../i18n'
import { refusal, upload } from './attachments'

vi.mock('../api/client', () => ({ api: { POST: vi.fn() } }))
afterEach(() => vi.resetAllMocks())

const file = new File(['abc'], 'a.txt')
const refused = (errors: Record<string, string>) => ({ error: { errorMessages: ['No.'], errors }, response: new Response(null, { status: 413 }) })

it('tells a full project and a file that does not fit from every other failure', () => {
  expect(refusal({ errorMessages: [], errors: { room: 'none' } })).toBe('attachment.full')
  expect(refusal({ errorMessages: [], errors: { room: 'some' } })).toBe('attachment.noFit')
  for (const other of [{ errorMessages: ['“a.txt” is larger than 25 MiB.'], errors: {} }, {}, undefined, null, 'Request Entity Too Large']) {
    expect(refusal(other), JSON.stringify(other)).toBe('attachment.failed')
  }
})

it('returns the file that was added', async () => {
  vi.mocked(api.POST).mockResolvedValue({ data: [{ id: '7', filename: 'a.txt' }], response: new Response() } as never)
  expect(await upload('DEMO-1', file)).toEqual({ saved: { id: '7', filename: 'a.txt' } })
})

it('returns why a file was not added', async () => {
  vi.mocked(api.POST).mockResolvedValueOnce(refused({ room: 'none' }) as never)
    .mockResolvedValueOnce(refused({ room: 'some' }) as never)
    .mockResolvedValueOnce(refused({}) as never)
    .mockRejectedValueOnce(new Error())
  expect(await upload('DEMO-1', file)).toEqual({ problem: 'attachment.full' })
  expect(await upload('DEMO-1', file)).toEqual({ problem: 'attachment.noFit' })
  expect(await upload('DEMO-1', file)).toEqual({ problem: 'attachment.failed' })
  expect(await upload('DEMO-1', file)).toEqual({ problem: 'attachment.failed' })
})

it('names the file and no size in every language', async () => {
  for (const { code } of languages) {
    await loadLanguage(code)
    for (const room of ['none', 'some']) {
      const text = i18n.global.t(refusal({ errors: { room } }), { name: 'a.txt' }, { locale: code })
      expect(text, code).toContain('a.txt')
      expect(text, code).not.toMatch(/\d/)
    }
  }
})
