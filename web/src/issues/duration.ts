const units = [144000, 28800, 3600, 60, 1]
const letters = 'wdhms'

export function seconds(input: string) {
  let rest = input.trim()
  if (/^\d+$/.test(rest)) rest += 'm'
  let last = -1
  let total = 0
  while (rest) {
    const part = /^(\d+)([wdhms])/.exec(rest)
    if (!part) return
    const index = letters.indexOf(part[2]!)
    if (index <= last) return
    last = index
    total += Number(part[1]) * units[index]!
    rest = rest.slice(part[0].length).trim()
  }
  if (last >= 0 && total <= 2147483647) return total
}

export function duration(value?: number) {
  if (value == null) return ''
  const parts: string[] = []
  for (const [index, unit] of units.entries()) {
    if (value >= unit) parts.push(Math.floor(value / unit) + letters[index]!)
    value %= unit
  }
  return parts.join(' ') || '0m'
}

export function estimates(value?: { originalEstimate?: string; remainingEstimate?: string }) {
  return { originalEstimate: value?.originalEstimate ?? '', remainingEstimate: value?.remainingEstimate ?? '' }
}

export type Estimates = ReturnType<typeof estimates>
export const invalidEstimate = (draft: Estimates) => Object.values(draft).some(v => v && seconds(v) == null)

export function estimateChange(draft: Estimates, before: Estimates) {
  return Object.fromEntries(Object.entries(draft).filter(([key, value]) => before[key as keyof Estimates] !== value)
    .map(([key, value]) => [key, value || null]))
}
