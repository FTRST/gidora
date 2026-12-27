import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import type { Card } from './moves'

export type EstimateField = Schemas['EstimateField']
/** By position of the column on the board, or by sprint, with 0 for the backlog. */
export type Sums = Schemas['Estimates']['sums']

export const estimateOf = (card: Card, field: EstimateField) => (card.fields as Record<string, unknown> | undefined)?.[field.id] as number | null | undefined

export function useEstimates() {
  const { t, n, locale } = useI18n()
  // Intl takes exact decimals as text, though the ES2023 types omit them.
  function show(value: number | string, missing = 0, chart = false) {
    const amount = new Intl.NumberFormat(locale.value, { maximumSignificantDigits: 21 }).format(value as number)
    return missing ? t(chart ? 'estimate.chartMissing' : 'estimate.totalMissing', { value: amount, count: n(missing) })
      : t('estimate.value', { value: amount })
  }
  /** The sum of a list, and how many of its issues are missing from it. */
  function showSum(sums: Sums, list: number) {
    const { sum, missing } = sums[list] ?? { sum: '0', missing: 0 }
    return show(sum, missing)
  }
  return { show, showSum }
}
