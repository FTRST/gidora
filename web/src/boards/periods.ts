import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { lengths } from './progress'

/** The periods that people can choose for a report. */
export function usePeriods() {
  const { t, n } = useI18n()
  return computed(() => lengths.map((days) => ({ value: String(days), label: t('progress.lastDays', { count: n(days) }, days) })))
}
