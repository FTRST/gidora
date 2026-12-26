import { expect, it } from 'vitest'
import { cloudSite, edits, percent, totals } from './jira'

it('accepts one Cloud label without a port or path', () => {
  expect(cloudSite('https://example.atlassian.net')).toBe(true)
  for (const extra of ['/', ':443', '.example.com', '?']) expect(cloudSite('https://example.atlassian.net' + extra)).toBe(false)
})
it('sends only filled addresses, keyed by Jira ID', () => {
  expect(edits([{ id: 'mei', email: ' mei@example.com ' }, { id: 'ada', email: '' }])).toEqual({ mei: 'mei@example.com' })
})
it('announces whole tens and waits for publication before 100 percent', () => {
  expect(percent(19, 100)).toBe(10)
  expect(percent(20, 18)).toBe(90)
  expect(percent(0, 0)).toBe(0)
})
it('counts saved records across projects', () => {
  expect(totals([{ issues: 2, files: 1, accounts: 1 }, { issues: 5, files: 2, accounts: 0 }])).toEqual({ issues: 7, files: 3, accounts: 1 })
})
