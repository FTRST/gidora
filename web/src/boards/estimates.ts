import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import type { Card } from './moves'

export type EstimateField = Schemas['EstimateField']
/** By position of the column on the board, or by sprint, with 0 for the backlog. */
export type Sums = Schemas['Estimates']['sums']

export const estimateOf = (card: Card, field: EstimateField) => (card.fields as Record<string, unknown> | undefined)?.[field.id] as number | null | undefined

export function useEstimates() {
  const { t, locale } = useI18n()
  // Intl takes exact decimals as text, though the ES2023 types omit them.
  const show = (value: number | string) => t('estimate.value', { value: new Intl.NumberFormat(locale.value, { maximumSignificantDigits: 21 }).format(value as number) })
  /** The sum of a list, and how many of its issues are missing from it. */
  function showSum(sums: Sums, list: number) {
    const { sum, missing } = sums[list] ?? { sum: '0', missing: 0 }
    return missing ? `${show(sum)} · ${t('estimate.missing', { count: missing })}` : show(sum)
  }
  return { show, showSum }
}
