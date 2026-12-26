import { expect, it } from 'vitest'
import { encode } from './customFields'

const field = { key: 'customfield_1', name: 'Cost', kind: 'float', options: [] }

it('keeps zero distinct from clearing and accepts a decimal comma or point', () => {
  expect(encode(field, '', 'en')).toEqual({ value: null })
  expect(encode(field, '-0.00', 'en')).toEqual({ value: 0 })
  expect(encode(field, '0012345,678901234500', 'de')).toEqual({ value: 12345.6789012345 })
  expect(encode(field, '-.25e+2', 'fr')).toEqual({ value: -25 })
})

it('rejects excess digits before rounding, grouping and numbers outside the server range', () => {
  for (const input of ['1.000000000000001', '1,234.56', '.', ' ', '1e-400', '1e309', '0xff']) {
    expect(encode(field, input, 'en')).toEqual({ error: 'custom.number' })
  }
})

it('sends very small decimals without rounding them to the nearest browser number', () => {
  const input = '1.23456789012345e-320'
  expect(JSON.stringify(encode(field, input, 'en').value)).toBe(input)
})
