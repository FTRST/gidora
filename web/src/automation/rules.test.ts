import { expect, it } from 'vitest'
import en from '../locales/en.json'
import { differing, draftOf, events, message, rebase, type Draft } from './rules'

const comment = (text: string) => ({ ruleKey: 'gidora:comment', parameters: { text } })
const before: Draft = { name: 'Thanks', event: 'created', jql: 'labels = x', actions: [comment('One')] }

it('finds what was changed', () => {
  expect(differing(before, { ...before, name: ' Thanks ', actions: [comment('One')] })).toEqual([])
  expect(differing(before, { ...before, jql: '', actions: [comment('One'), comment('Two')] })).toEqual(['jql', 'actions'])
  const update = (parameters: Record<string, string>): Draft => ({ ...before, actions: [{ ruleKey: 'system:update-field', parameters }] })
  expect(differing(update({ field: 'labels', value: 'a' }), update({ value: 'a', field: 'labels' }))).toEqual([])
  expect(differing({ ...before, actions: [comment('One'), comment('Two')] }, { ...before, actions: [comment('Two'), comment('One')] })).toEqual(['actions'])
})

it('joins two versions, where the own changes win', () => {
  const mine: Draft = { ...before, name: 'Mine', actions: [comment('Mine')] }
  const theirs: Draft = { name: 'Theirs', event: 'moved', jql: '', actions: [comment('One')] }
  expect(rebase(before, mine, theirs)).toEqual({ name: 'Mine', event: 'moved', jql: '', actions: [comment('Mine')] })
  expect(rebase(before, before, theirs)).toEqual(theirs)
})

it('starts empty', () => {
  expect(draftOf()).toEqual({ name: '', event: '', jql: '', actions: [] })
})

it('has a text for each event', () => {
  for (const event of events) expect(en).toHaveProperty([message('event', event)])
})

it('keeps the schedule with its event when two people edit a rule', () => {
  const scheduled: Draft = { ...before, event: 'scheduled', schedule: { days: ['monday'], time: '09:00', timeZone: 'UTC' } }
  const later: Draft = { ...scheduled, schedule: { ...scheduled.schedule!, time: '09:15' } }
  expect(differing(scheduled, later)).toEqual(['event'])
  expect(rebase(scheduled, later, before)).toEqual(later)
  expect(rebase(scheduled, before, later)).toEqual(before)
  expect(rebase(scheduled, { ...scheduled, name: 'Reminder' }, later)).toEqual({ ...later, name: 'Reminder' })
})
