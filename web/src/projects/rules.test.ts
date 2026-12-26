import { expect, it } from 'vitest'
import { suggestKey } from './rules'

it.each([
  ['Demo shop', 'DS'],
  ['Website', 'WEBS'],
  ['Büro für Öffentlichkeitsarbeit', 'BFO'],
  ['2 Go team', 'GT'],
  ['a b c d e f g h i j k l', 'ABCDEFGHIJ'],
  ['X', ''],
  ['חנות', ''],
])('suggests a key for %s', (name, key) => expect(suggestKey(name)).toBe(key))
